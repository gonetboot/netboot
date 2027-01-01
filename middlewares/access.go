// Copyright Netboot Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package middlewares

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/actor"
)

// keyAdmission is where how a request got in is kept.
const keyAdmission = "netboot.admission"

// admission is how a request got in: what it showed, whose that is, and the rules that let
// them pass. With those, all of it can be asked again.
type admission struct {
	service    *accounts.Service
	credential string
	byCookie   bool
	rules      []rule

	caller *accounts.Caller
}

// rule is why somebody may not, or nothing for whoever may.
type rule func(caller *accounts.Caller) error

// ask looks up who it is, as they are now, and goes through the rules that there are so far.
func (a *admission) ask(ctx context.Context, c *gin.Context) error {
	caller, err := a.service.Who(ctx, a.credential)
	if err != nil {
		if a.byCookie && apierr.CodeOf(err) == apierr.CodeUnauthorized {
			ClearSession(c)
		}
		return err
	}
	for _, mayNot := range a.rules {
		if err := mayNot(caller); err != nil {
			return err
		}
	}
	a.caller = caller
	c.Request = c.Request.WithContext(actor.With(c.Request.Context(), caller.Actor()))
	return nil
}

// OwnPages refuses what the page of another site asks for: see foreign. It is for what
// anybody may do. Who does it for everything else.
func OwnPages() gin.HandlerFunc {
	return func(c *gin.Context) {
		if foreign(c) {
			response.Fail(c, notFromHere())
		}
	}
}

func notFromHere() error {
	return apierr.Forbidden("This came from the page of another site, so nothing was done.")
}

// Who finds out who a request is from, and refuses it when it is from nobody: a script sends
// an API token, and a browser its cookie.
func Who(service *accounts.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		// A request that sends a token goes by that alone. It is not let in after all because it
		// came from a browser somebody is signed in with.
		a := &admission{service: service, credential: bearer(c)}
		if a.credential == "" {
			a.credential = cookieOf(c)
			a.byCookie = a.credential != ""
		}
		if a.credential == "" {
			response.Fail(c, apierr.Unauthorized("Sign in first, or send an API token as a bearer token."))
			return
		}
		if a.byCookie && foreign(c) {
			response.Fail(c, notFromHere())
			return
		}
		if err := a.ask(c.Request.Context(), c); err != nil {
			response.Fail(c, err)
			return
		}
		c.Set(keyAdmission, a)
		response.AskAgain(c, func(ctx context.Context) error { return a.ask(ctx, c) })
	}
}

// Visitor is who a browser is signed in as, for what anybody may ask: nil is nobody.
func Visitor(c *gin.Context, service *accounts.Service) (*accounts.Caller, error) {
	cookie := cookieOf(c)
	if cookie == "" {
		return nil, nil
	}
	caller, err := service.Who(c.Request.Context(), cookie)
	if apierr.CodeOf(err) == apierr.CodeUnauthorized {
		ClearSession(c)
		return nil, nil
	}
	return caller, err
}

// cookieOf is the session that a browser shows, and nothing where it has none.
func cookieOf(c *gin.Context) string {
	for _, name := range sessionCookies(c) {
		if cookie, _ := c.Cookie(name); cookie != "" { // It fails for nothing but there being none.
			return cookie
		}
	}
	return ""
}

func bearer(c *gin.Context) string {
	scheme, token, found := strings.Cut(c.GetHeader("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// Caller is who a request is from. It is for handlers behind Who.
func Caller(c *gin.Context) *accounts.Caller { return admitted(c).caller }

func admitted(c *gin.Context) *admission {
	return c.MustGet(keyAdmission).(*admission) //nolint:forcetypeassert // only Who sets it
}

// SeesSecrets reports whether the caller may read passwords and keys that machines are told.
// That is whoever could also change them, so a token that may only look does not.
func SeesSecrets(c *gin.Context) bool { return Caller(c).Role.AtLeast(models.RoleOperator) }

// only refuses whoever a rule is against, and has the rule asked again with the rest.
func only(mayNot rule) gin.HandlerFunc {
	return func(c *gin.Context) {
		a := admitted(c)
		if err := mayNot(a.caller); err != nil {
			response.Fail(c, err)
			return
		}
		a.rules = append(a.rules, mayNot)
	}
}

// OwnPassword refuses somebody whose password was chosen by somebody else, until they have
// chosen their own.
func OwnPassword() gin.HandlerFunc {
	return only(func(caller *accounts.Caller) error {
		if caller.User.MustChangePassword {
			return apierr.PasswordChange()
		}
		return nil
	})
}

// AtLeast refuses whoever may do less than a role.
func AtLeast(role models.Role) gin.HandlerFunc {
	who := map[models.Role]string{models.RoleOperator: "operators and admins", models.RoleAdmin: "admins"}[role]
	return only(func(caller *accounts.Caller) error {
		if !caller.Role.AtLeast(role) {
			return apierr.Forbidden("This is for %s.", who)
		}
		return nil
	})
}

// InPerson refuses an API token. With what is behind this, a token could make itself another
// one or an account, and then revoking it would not help.
func InPerson() gin.HandlerFunc {
	return only(func(caller *accounts.Caller) error {
		if !caller.InPerson() {
			return apierr.Forbidden("An API token can’t do this. It takes somebody who is signed in.")
		}
		return nil
	})
}

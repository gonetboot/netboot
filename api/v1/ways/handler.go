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

// Package ways is what an admin sets up so that people can sign in with an account from
// elsewhere: a directory, OpenID Connect and SAML.
package ways

import (
	"cmp"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin"
	service "github.com/gonetboot/netboot/services/ways"
)

// Handler answers for them.
type Handler struct {
	ways     *service.Service
	settings *settings.Service
	accounts *accounts.Service
}

// NewHandler makes one.
func NewHandler(ways *service.Service, set *settings.Service, people *accounts.Service) *Handler {
	return &Handler{ways: ways, settings: set, accounts: people}
}

// way is one of them in short.
type way struct {
	Kind   models.Source `json:"kind"`
	On     bool          `json:"on"`
	SetUp  bool          `json:"set_up"` // somebody has said something about it
	Name   string        `json:"name"`   // what its button says, where it has one
	Health health        `json:"health"`
}

// health is how it does, by the last time that it was asked or that somebody signed in with it.
type health struct {
	State   service.State `json:"state"`
	AskedAt *time.Time    `json:"asked_at"`
	Since   *time.Time    `json:"since"` // it has been like that
	Asking  bool          `json:"asking"`

	// How far one comes with it while it does not work, and what to look at then.
	Steps []step `json:"steps"`
	Says  string `json:"says"`
}

// step is one of the things that are gone through to see whether a way works.
type step struct {
	Name   string       `json:"name"`
	State  signin.State `json:"state"`
	Title  string       `json:"title"`
	Detail string       `json:"detail"`
}

func newSteps(trial signin.Trial) []step {
	steps := make([]step, len(trial))
	for i, one := range trial {
		steps[i] = step(one)
	}
	return steps
}

func newWay(is service.Way) way {
	return way{
		Kind: is.Source, On: is.On, SetUp: is.SetUp, Name: is.Button,
		Health: health{
			State: is.State, AskedAt: known(is.AskedAt), Since: known(is.Since), Asking: is.Asking,
			Steps: newSteps(is.Steps), Says: is.Says,
		},
	}
}

// known is a time, or null for none.
func known(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	return &at
}

// whole is one of them with all that there is to set.
type whole struct {
	way

	Settings map[string]string `json:"settings"`
	Fixed    map[string]string `json:"fixed"`   // by which variable of the environment, for those that are
	Secrets  map[string]bool   `json:"secrets"` // whether there is one, which is all that is said of it

	// Address is where whoever asks has reached this server, or where the settings say that
	// people do. A provider sends them back there while nobody has said anything else.
	Address     string       `json:"address"`
	Certificate *certificate `json:"certificate"`
}

// certificate is what this server signs with for SAML, for whoever has to know it.
type certificate struct {
	From   time.Time `json:"from"`
	Until  time.Time `json:"until"`
	SHA256 string    `json:"sha256"`
	PEM    string    `json:"pem"`
}

// of is the way that an address is about. For what is none, it says so and answers false.
func (h *Handler) of(c *gin.Context) (models.Source, bool) {
	kind := models.Source(c.Param("way"))
	for _, one := range h.ways.All() {
		if one.Source == kind {
			return kind, true
		}
	}
	response.Fail(c, apierr.NotFound("There is no such way to sign in."))
	return "", false
}

func (h *Handler) address(c *gin.Context) string {
	return cmp.Or(h.settings.Now().PublicURL, middlewares.Address(c))
}

// send answers with all of a way.
func (h *Handler) send(c *gin.Context, source models.Source) {
	body := whole{way: newWay(h.ways.Way(source)), Address: h.address(c)}
	body.Settings, body.Fixed, body.Secrets = h.ways.Settings(source)
	if source == models.SourceSAML {
		// One that cannot be read is why the way does not work, which is said there.
		if is, err := h.ways.Certificate(); err == nil && is != nil {
			body.Certificate = &certificate{From: is.From, Until: is.Until, SHA256: is.SHA256, PEM: is.PEM}
		}
	}
	response.OK(c, body)
}

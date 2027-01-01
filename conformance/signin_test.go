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

//go:build conformance

package conformance

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/html"
)

// thePassword is that of everybody at the company, see company/company.sh.
const thePassword = "Correct horse 1"

// atCompany is who works there, and what each is to Netboot.
var atCompany = []struct {
	name, fullName, email, role string
}{
	{"hana", "Hana Sato", "hana@example.net", "admin"},
	{"farah", "Farah Nasser", "farah@example.net", "operator"},
	{"gustav", "Gustav Lind", "", ""},
}

// What people are told, and whoever sets it up.
const (
	inNoGroup   = "Your account is not in a group that can use Netboot. Ask whoever looks after it."
	unencrypted = "Turn on StartTLS, or give an address that begins with ldaps://."
	untrusted   = "Is its certificate from an authority of your own? Then paste that of the authority under Seldom needed."
)

// TestSignIn has people sign in whose password is kept somewhere else, by the servers that
// companies have for that. The other tests have one of their own for each kind, which are only as
// particular as whoever wrote them.
//
// It does what a browser does and is none. What real ones make of the cookies is tried in
// frontend/e2e.
func TestSignIn(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("those servers are in containers, for which this takes Docker")
	}
	t.Run("OpenLDAP", func(t *testing.T) {
		t.Parallel()
		there := directory(t, "openldap", "389")
		s := signingIn(t)
		settings := map[string]string{
			"directory_url": "ldap://" + there.address, "directory_base_dn": "ou=people,dc=example,dc=net",
			"directory_bind_dn": "cn=netboot,ou=service,dc=example,dc=net", "directory_bind_password": thePassword,
			"directory_group_roles": "cn=netboot-admins,ou=groups,dc=example,dc=net=admin\ncn=netboot-operators,ou=groups,dc=example,dc=net=operator",
		}
		s.tried(t, "directory", settings, "farah", thePassword, unencrypted)
		settings["directory_start_tls"] = "true"
		s.tried(t, "directory", settings, "farah", thePassword, untrusted)
		settings["directory_ca_certificate"] = there.file(t, "/company/cert.pem")
		s.tried(t, "directory", settings, "farah", "not that one", "Everything else is right. Type their password again.")
		s.tried(t, "directory", settings, "farah", thePassword, "farah would sign in as an operator.")
		s.set(t, "directory", settings)
		s.companySignsIn(t)
	})

	t.Run("Active Directory", func(t *testing.T) {
		t.Parallel()
		there := directory(t, "samba", "636", "389")
		s := signingIn(t)
		settings := map[string]string{
			"directory_url": "ldap://" + there.also, "directory_base_dn": "DC=corp,DC=example,DC=net",
			"directory_bind_dn": "netboot@corp.example.net", "directory_bind_password": thePassword,
			// One of them is written as the directory has it, and the other as somebody might.
			"directory_group_roles": "CN=netboot-admins,CN=Users,DC=corp,DC=example,DC=net=admin\ncn=Netboot-Operators, cn=users, dc=corp, dc=example, dc=net=operator",
		}
		s.tried(t, "directory", settings, "farah", thePassword, unencrypted)
		settings["directory_url"] = "ldaps://" + there.address
		s.tried(t, "directory", settings, "farah", thePassword, untrusted)
		settings["directory_ca_certificate"] = there.file(t, "/company/cert.pem")
		s.tried(t, "directory", settings, "farah", thePassword, "farah would sign in as an operator.")
		s.set(t, "directory", settings)
		s.companySignsIn(t)

		farah := s.visitor(t).signsIn(t, "farah", thePassword, "")
		for _, name := range []string{"FARAH", "farah@corp.example.net"} {
			if again := s.visitor(t).signsIn(t, name, thePassword, ""); again.ID != farah.ID {
				t.Errorf("%s is not who farah is, but %+v", name, again)
			}
		}
		s.visitor(t).signsIn(t, "left", thePassword, "Your account in the directory is disabled.")
		s.visitor(t).signsIn(t, "new", thePassword, "Your password has to be changed before you can sign in here.")

		// Somebody who marries stays who they are.
		there.run(t, "samba-tool", "user", "rename", "farah", "--samaccountname=farah.sato", "--surname=Sato", "--reset-cn", "--display-name=Farah Sato")
		if married := s.visitor(t).signsIn(t, "farah.sato", thePassword, ""); married.ID != farah.ID || married.Username != "farah.sato" || married.FullName != "Farah Sato" {
			t.Errorf("farah was %+v and is %+v", farah, married)
		}
		// And whoever leaves the group is out.
		there.run(t, "samba-tool", "group", "removemembers", "netboot-admins", "hana")
		s.visitor(t).signsIn(t, "hana", thePassword, inNoGroup)
	})

	t.Run("OpenID Connect", func(t *testing.T) {
		t.Parallel()
		s := signingIn(t)
		there := keycloak(t)
		there.ask(t, "POST", "/clients", map[string]any{
			"clientId": "netboot", "secret": "what Keycloak gave us", "redirectUris": []string{s.url + "/api/v1/sso/oidc/callback"},
			"protocolMappers": []any{map[string]any{
				"name": "groups", "protocol": "openid-connect", "protocolMapper": "oidc-group-membership-mapper",
				"config": map[string]string{"claim.name": "groups", "full.path": "false", "id.token.claim": "true", "userinfo.token.claim": "true"},
			}},
		}, nil)
		settings := map[string]string{
			"oidc_issuer": there.realm, "oidc_client_id": "netboot", "oidc_client_secret": "what Keycloak gave us",
			"oidc_group_roles": "netboot-admins=admin\nnetboot-operators=operator",
		}
		s.tried(t, "oidc", settings, "", "", "People would be sent there, and come back signed in. The client secret is only tried when somebody does.")
		s.set(t, "oidc", settings)
		s.companyComesBack(t, "oidc")
	})

	t.Run("SAML", func(t *testing.T) {
		t.Parallel()
		s := signingIn(t)
		there := keycloak(t)

		// Keycloak is given the file that this server has for that, and makes a client of it.
		s.ask(t, "POST", "/settings/sign-in/saml/key", map[string]string{}, nil)
		var client map[string]any
		there.askWith(t, "POST", "/client-description-converter", "application/xml", s.metadata(t), &client)
		if signs := client["attributes"].(map[string]any)["saml.client.signature"]; signs != "true" {
			t.Errorf("Keycloak does not look at who signed what it is asked: %v", client["attributes"])
		}
		mapper := func(name, kind string, config map[string]string) map[string]any {
			return map[string]any{"name": name, "protocol": "saml", "protocolMapper": kind, "config": config}
		}
		client["protocolMappers"] = []any{
			mapper("groups", "saml-group-membership-mapper", map[string]string{"attribute.name": "groups", "full.path": "false", "single": "true"}),
			mapper("username", "saml-user-property-mapper", map[string]string{"attribute.name": "uid", "user.attribute": "username"}),
			mapper("email", "saml-user-property-mapper", map[string]string{"attribute.name": "mail", "user.attribute": "email"}),
			mapper("name", "saml-user-attribute-mapper", map[string]string{"attribute.name": "displayName", "user.attribute": "full"}),
		}
		there.ask(t, "POST", "/clients", client, nil)
		settings := map[string]string{
			"saml_metadata_url": there.realm + "/protocol/saml/descriptor",
			"saml_group_roles":  "netboot-admins=admin\nnetboot-operators=operator",
		}
		s.tried(t, "saml", settings, "", "", "People would be sent to "+strings.TrimPrefix(there.realm, "http://")+"/protocol/saml, and come back signed in.")
		s.set(t, "saml", settings)
		s.companyComesBack(t, "saml")
	})
}

// signingIn is a server that nobody but its admin has an account on.
func signingIn(t *testing.T) *server {
	t.Helper()
	s, err := start(folder(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the end of what the server said:\n%s", last(20, s.said.String()))
		}
	})
	return s
}

// tried has an admin try a way before it is saved, with somebody or without.
func (s *server) tried(t *testing.T, way string, settings map[string]string, name, password, says string) {
	t.Helper()
	var came struct {
		Says  string
		Steps json.RawMessage
	}
	s.ask(t, "POST", "/settings/sign-in/"+way+"/try", map[string]any{"settings": settings, "username": name, "password": password}, &came)
	if came.Says != says {
		t.Errorf("trying it says %q and not %q: %s", came.Says, says, came.Steps)
	}
}

// set has people sign in like that from now on.
func (s *server) set(t *testing.T, way string, settings map[string]string) {
	t.Helper()
	settings[way+"_enabled"] = "true"
	s.ask(t, "PATCH", "/settings/sign-in/"+way, settings, nil)
	var all struct {
		Ways []struct {
			Kind   string
			Health struct{ State, Says string }
		}
	}
	s.ask(t, "POST", "/settings/sign-in", nil, &all)
	for _, one := range all.Ways {
		if one.Kind == way && one.Health.State != "working" {
			t.Errorf("it is %s: %s", one.Health.State, one.Health.Says)
		}
	}
}

// metadata is what a SAML provider is told of a server.
func (s *server) metadata(t *testing.T) []byte {
	t.Helper()
	res, err := s.client.Get(s.url + "/api/v1/settings/sign-in/saml/metadata?address=" + url.QueryEscape(s.url))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	metadata, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatal(res.Status, err)
	}
	return metadata
}

// companySignsIn has everybody sign in with their name and their password.
func (s *server) companySignsIn(t *testing.T) {
	t.Helper()
	for _, who := range atCompany {
		if who.role == "" {
			s.visitor(t).signsIn(t, who.name, thePassword, inNoGroup)
			continue
		}
		s.visitor(t).signsIn(t, who.name, thePassword, "").is(t, account{0, who.name, who.fullName, who.email, who.role, "directory"})
	}
	const wrong = "That name and that password don’t go together."
	s.visitor(t).signsIn(t, "farah", "not that one", wrong)
	s.visitor(t).signsIn(t, "nobody", thePassword, wrong)
	s.visitor(t).signsIn(t, "gustav)(memberOf=*", thePassword, wrong)
	// An account that is kept here is not one of theirs, whoever has it there.
	s.visitor(t).signsIn(t, "conformance", thePassword, wrong)
}

// companyComesBack has everybody sign in at their provider.
func (s *server) companyComesBack(t *testing.T, way string) {
	t.Helper()
	for _, who := range atCompany {
		v := s.visitor(t)
		if who.role == "" {
			v.comesBack(t, way, who.name, inNoGroup)
			continue
		}
		first := v.comesBack(t, way, who.name, "")
		first.is(t, account{0, who.name, who.fullName, who.email, who.role, way})
		// The provider still knows them, and asks nothing. They are the same person here.
		if again := v.comesBack(t, way, who.name, ""); again.ID != first.ID {
			t.Errorf("%s is %+v first, and then %+v", who.name, first, again)
		}
	}
	// Somebody there has the name of an account that is kept here.
	s.visitor(t).comesBack(t, way, "conformance", "Somebody else is called conformance here. Ask whoever looks after Netboot.")
}

// account is whom the server takes somebody for.
type account struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Source   string `json:"source"`
}

func (a account) is(t *testing.T, want account) {
	t.Helper()
	want.ID = a.ID
	if a != want {
		t.Errorf("they are %+v, and not %+v", a, want)
	}
}

// visitor is somebody at a browser.
type visitor struct {
	http.Client
	server string
}

func (s *server) visitor(t *testing.T) *visitor {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &visitor{http.Client{Jar: jar, Timeout: time.Minute}, s.url}
}

// known is as whom they are signed in, and why they are not.
func (v *visitor) known(t *testing.T) (me account, refused string) {
	t.Helper()
	res, err := v.Get(v.server + "/api/v1/auth")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var door struct {
		Me      account
		Refused struct{ Message string }
	}
	if err := json.NewDecoder(res.Body).Decode(&door); err != nil {
		t.Fatal(err)
	}
	return door.Me, door.Refused.Message
}

// signsIn has them give their name and password on the sign-in page, which may not let them in.
func (v *visitor) signsIn(t *testing.T, name, password, refused string) account {
	t.Helper()
	body, err := json.Marshal(map[string]string{"username": name, "password": password})
	if err != nil {
		t.Fatal(err)
	}
	res, err := v.Post(v.server+"/api/v1/auth/sign-in", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var says struct{ Error string }
	if res.StatusCode != http.StatusOK {
		_ = json.NewDecoder(res.Body).Decode(&says)
	}
	if says.Error != refused {
		t.Errorf("%s is told %q (%s), and not %q", name, says.Error, res.Status, refused)
	}
	me, _ := v.known(t)
	if (refused == "") != (me.ID != 0) {
		t.Errorf("%s is signed in as %+v", name, me)
	}
	return me
}

// comesBack has them press the button of their provider, sign in there, and come back.
func (v *visitor) comesBack(t *testing.T, way, name, refused string) account {
	t.Helper()
	res, err := v.Get(v.server + "/api/v1/sso/" + way + "/sign-in?next=%2Fmachines")
	// There is a page to type at, and with SAML one more that sends itself.
	for range 3 {
		if err != nil || strings.HasPrefix(res.Request.URL.String(), v.server) {
			break
		}
		var to string
		var fields url.Values
		if to, fields, err = form(res); err == nil {
			if fields.Has("username") {
				fields.Set("username", name)
				fields.Set("password", thePassword)
			}
			res, err = v.PostForm(to, fields)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	me, says := v.known(t)
	at := strings.TrimPrefix(res.Request.URL.String(), v.server)
	want := "/machines"
	if refused != "" {
		want = "/login?next=%2Fmachines"
	}
	if at != want || says != refused || (refused == "") != (me.ID != 0) {
		t.Errorf("%s is at %s as %+v, and is told %q", name, at, me, says)
	}
	return me
}

// form is the one that a page has on it: where it goes, and what is in it already.
func form(page *http.Response) (to string, fields url.Values, err error) {
	defer func() { _ = page.Body.Close() }()
	doc, err := html.Parse(page.Body)
	if err != nil {
		return "", nil, err
	}
	fields = url.Values{}
	for node := range doc.Descendants() {
		has := map[string]string{}
		for _, a := range node.Attr {
			has[a.Key] = a.Val
		}
		switch {
		case node.Data == "form" && to == "":
			where, err := page.Request.URL.Parse(has["action"])
			if err != nil {
				return "", nil, err
			}
			to = where.String()
		case node.Data == "input" && has["name"] != "":
			fields.Set(has["name"], has["value"])
		}
	}
	if to == "" {
		return "", nil, fmt.Errorf("%s has no form on it (%s)", page.Request.URL, page.Status)
	}
	return to, fields, nil
}

// company is an image with either directory.
var company = sync.OnceValues(func() (string, error) {
	const name = "netboot-conformance-company"
	return name, inProject(nil, "docker", "build", "-q", "-t", name, "conformance/company")
})

// container is one that runs, and goes when its test is over.
type container struct {
	name          string
	at            map[string]string // where its ports are on this computer
	address, port string            // the first of them
	also          string            // and the second
}

func contained(t *testing.T, ports []string, args ...string) *container {
	t.Helper()
	_, name, _ := strings.Cut(t.Name(), "/")
	c := &container{name: "netboot-conformance-" + strings.ToLower(strings.ReplaceAll(name, "_", "-")), at: map[string]string{}}
	run := []string{"run", "--detach", "--rm", "--name", c.name}
	for _, port := range ports {
		run = append(run, "--publish", "127.0.0.1::"+port)
	}
	if said, err := exec.Command("docker", append(run, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, said)
	}
	t.Cleanup(func() {
		if t.Failed() {
			said, _ := exec.Command("docker", "logs", c.name).CombinedOutput()
			t.Logf("the end of what %s said:\n%s", c.name, last(20, string(said)))
		}
		_ = exec.Command("docker", "rm", "--force", c.name).Run()
	})
	for _, port := range ports {
		said, err := exec.Command("docker", "port", c.name, port+"/tcp").Output()
		if err != nil {
			t.Fatal(err)
		}
		c.at[port] = strings.TrimSpace(string(said))
	}
	if c.address = c.at[ports[0]]; len(ports) > 1 {
		c.also = c.at[ports[1]]
	}
	_, c.port, _ = strings.Cut(c.address, ":")
	return c
}

// run has something done in it.
func (c *container) run(t *testing.T, command ...string) string {
	t.Helper()
	said, err := exec.Command("docker", append([]string{"exec", c.name}, command...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", command, err, said)
	}
	return string(said)
}

func (c *container) file(t *testing.T, path string) string {
	t.Helper()
	return c.run(t, "cat", path)
}

// until waits for something that takes a while after a start.
func until(t *testing.T, what string, there func() error) {
	t.Helper()
	var err error
	for by := time.Now().Add(3 * time.Minute); time.Now().Before(by); time.Sleep(500 * time.Millisecond) {
		if err = there(); err == nil {
			return
		}
	}
	t.Fatalf("%s is not there: %v", what, err)
}

// directory is one of either kind, once everybody is in it.
func directory(t *testing.T, kind string, ports ...string) *container {
	t.Helper()
	image, err := company()
	if err != nil {
		t.Fatal(err)
	}
	// A domain keeps who may do what with a file where only an administrator may write.
	c := contained(t, ports, "--hostname", "dc1", "--cap-add", "SYS_ADMIN", image, kind)
	until(t, kind, func() error {
		said, err := exec.Command("docker", "logs", c.name).CombinedOutput()
		if err == nil && !strings.Contains(string(said), "The directory is there.") {
			err = errors.New("it is still at it")
		}
		return err
	})
	if kind == "samba" { // which says so before it listens
		until(t, kind, func() error {
			return exec.Command("docker", "exec", c.name, "bash", "-c", "true < /dev/tcp/127.0.0.1/636").Run()
		})
	}
	return c
}

// provider is Keycloak, with everybody of the company in a realm of its own.
type provider struct {
	*container

	realm string // where that is
	admin string // the same for whoever looks after it
	token string
}

var provided = sync.OnceValues(func() (string, error) {
	const name = "netboot-conformance-keycloak"
	return name, inProject(nil, "docker", "build", "-q", "-t", name, "conformance/keycloak")
})

func keycloak(t *testing.T) *provider {
	t.Helper()
	image, err := provided()
	if err != nil {
		t.Fatal(err)
	}
	c := contained(t, []string{"8080"}, "--env", "KC_BOOTSTRAP_ADMIN_USERNAME=admin", "--env", "KC_BOOTSTRAP_ADMIN_PASSWORD="+thePassword, image, "start-dev")
	// To a browser this is another site than 127.0.0.1, where Netboot is.
	at := "http://localhost:" + c.port
	p := &provider{container: c, realm: at + "/realms/company", admin: at + "/admin/realms"}
	until(t, "Keycloak", func() error {
		res, err := http.PostForm(at+"/realms/master/protocol/openid-connect/token", url.Values{
			"grant_type": {"password"}, "client_id": {"admin-cli"}, "username": {"admin"}, "password": {thePassword},
		})
		if err != nil {
			return err
		}
		defer func() { _ = res.Body.Close() }()
		var given struct {
			Token string `json:"access_token"`
		}
		err = json.NewDecoder(res.Body).Decode(&given)
		p.token = given.Token
		if err == nil && p.token == "" {
			err = errors.New(res.Status)
		}
		return err
	})

	groups := map[string][]string{"admin": {"/netboot-admins", "/staff"}, "operator": {"/netboot-operators", "/staff"}, "": {"/staff"}}
	person := func(name, fullName, email, role string) map[string]any {
		first, family, _ := strings.Cut(fullName, " ")
		return map[string]any{
			"username": name, "firstName": first, "lastName": family, "email": cmp.Or(email, name+"@example.net"), "emailVerified": true, "enabled": true,
			"attributes": map[string][]string{"full": {fullName}}, "groups": groups[role],
			"credentials": []any{map[string]any{"type": "password", "value": thePassword}},
		}
	}
	people := []any{person("conformance", "Somebody Else", "", "admin")}
	for _, who := range atCompany {
		people = append(people, person(who.name, who.fullName, who.email, who.role))
	}
	p.ask(t, "POST", "", map[string]any{
		"realm": "company", "enabled": true, "users": people,
		"groups": []any{map[string]string{"name": "netboot-admins"}, map[string]string{"name": "netboot-operators"}, map[string]string{"name": "staff"}},
	}, nil)
	p.admin += "/company"
	return p
}

// ask has whoever looks after it do something.
func (p *provider) ask(t *testing.T, method, path string, in, out any) {
	t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	p.askWith(t, method, path, "application/json", body, out)
}

func (p *provider) askWith(t *testing.T, method, path, kind string, body []byte, out any) {
	t.Helper()
	req, err := http.NewRequest(method, p.admin+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", kind)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	said, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode >= http.StatusMultipleChoices {
		t.Fatalf("Keycloak does not %s %s: %s\n%s", method, path, res.Status, said)
	}
	if out != nil {
		if err := json.Unmarshal(said, out); err != nil {
			t.Fatal(err)
		}
	}
}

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

package response_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

func ask(t *testing.T, target, body string, handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/things", handler)
	engine.POST("/things/:id", handler)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(body)))
	return recorder
}

func TestAnswers(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		handler gin.HandlerFunc
		status  int
		body    string
	}{
		"a thing":       {func(c *gin.Context) { response.OK(c, gin.H{"a": 1}) }, 200, `{"a":1}`},
		"a new one":     {func(c *gin.Context) { response.Created(c, gin.H{"a": 1}) }, 201, `{"a":1}`},
		"one to come":   {func(c *gin.Context) { response.Accepted(c, gin.H{"a": 1}) }, 202, `{"a":1}`},
		"nothing":       {response.NoContent, 204, ``},
		"a list":        {func(c *gin.Context) { response.Items(c, []int{1}) }, 200, `{"items":[1]}`},
		"an empty list": {func(c *gin.Context) { response.Items[int](c, nil) }, 200, `{"items":[]}`},
		"a part of one": {func(c *gin.Context) { response.Paginated(c, []int{3}, 9, 1, 2) }, 200, `{"items":[3],"total":9,"limit":1,"offset":2}`},
		"past the end":  {func(c *gin.Context) { response.Paginated[int](c, nil, 9, 1, 20) }, 200, `{"items":[],"total":9,"limit":1,"offset":20}`},
	} {
		got := ask(t, "/things", "", c.handler)
		check.Equal(t, name+": status", got.Code, c.status)
		check.Equal(t, name+": body", got.Body.String(), c.body)
	}
}

func TestFailSaysWhatAClientMayKnow(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]struct {
		err  error
		code apierr.Code
	}{
		"one for clients":         {fmt.Errorf("save: %w", apierr.Conflict("That name is taken.")), apierr.CodeConflict},
		"a row that is not there": {gorm.ErrRecordNotFound, apierr.CodeNotFound},
		"a duplicate":             {gorm.ErrDuplicatedKey, apierr.CodeConflict},
		"something still in use":  {gorm.ErrForeignKeyViolated, apierr.CodeInUse},
		"a client that hung up":   {context.Canceled, apierr.CodeCancelled},
		"one that took too long":  {context.DeadlineExceeded, apierr.CodeUnavailable},
		"anything else":           {errors.New("a secret detail"), apierr.CodeInternal},
	} {
		var log bytes.Buffer
		got := ask(t, "/things", "", func(c *gin.Context) {
			response.Begin(c, "r-1", slog.New(slog.NewTextHandler(&log, nil)))
			response.Fail(c, want.err)
		})
		var body response.ErrorBody
		check.OK(t, json.Unmarshal(got.Body.Bytes(), &body))
		check.Equal(t, name+": code", body.Code, want.code)
		check.Equal(t, name+": number", body.RequestID, "r-1")
		check.True(t, name+": has a sentence", body.Error != "")
		check.Lacks(t, got.Body.String(), "secret")
		check.Equal(t, name+": is in the log as an error", strings.Contains(log.String(), "request failed"), want.code == apierr.CodeInternal)
	}

	got := ask(t, "/things", "", func(c *gin.Context) {
		wrong := apierr.Fields{}
		wrong.Add("name", "A name is needed.")
		response.Fail(c, wrong.Err())
	})
	check.Contains(t, got.Body.String(), `"fields":{"name":"A name is needed."}`)
}

func TestWhatIsLongIsCutWhereALetterEnds(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{"": "", "four": "four", "fives": "five…", "éé": "éé", "aéé": "aé…"} {
		check.Equal(t, text, response.Cut(text, 4), want)
	}
	var log bytes.Buffer
	ask(t, "/things", "", func(c *gin.Context) {
		response.Begin(c, "r-1", slog.New(slog.NewTextHandler(&log, nil)))
		response.Fail(c, errors.New(strings.Repeat("a", 5000)))
	})
	check.True(t, "so is a fault of the server in its log", log.Len() < 1500 && strings.Contains(log.String(), "a…"))
}

func TestBind(t *testing.T) {
	t.Parallel()
	type thing struct {
		Name string `json:"name"`
		Size int    `json:"size"`
		On   bool   `json:"on"`
		Tags []struct {
			Color string `json:"color"`
		} `json:"tags"`
		More map[string]string         `json:"more"`
		In   response.Nullable[uint64] `json:"in"`
	}
	bind := func(body string) (thing, response.ErrorBody) {
		var into thing
		var failed response.ErrorBody
		got := ask(t, "/things", body, func(c *gin.Context) {
			if response.Bind(c, &into) {
				response.NoContent(c)
			}
		})
		if got.Code != http.StatusNoContent {
			check.OK(t, json.Unmarshal(got.Body.Bytes(), &failed))
		}
		return into, failed
	}

	got, failed := bind(`{"name":"a","size":3} `)
	check.Equal(t, "what went wrong", failed, response.ErrorBody{})
	check.Equal(t, "what was read", got, thing{Name: "a", Size: 3})
	got, _ = bind(`{"in":7}`)
	check.True(t, "what can be nothing is something", got.In.To != nil && *got.In.To != nil && **got.In.To == 7)
	got, _ = bind(`{"in":null}`)
	check.True(t, "it was emptied, and not left out", got.In.To != nil && *got.In.To == nil)

	for body, want := range map[string]response.ErrorBody{
		``:                         {Code: apierr.CodeBadRequest, Error: "This request needs a body."},
		`{"title":"a"}`:            {Code: apierr.CodeBadRequest, Error: "This request has no field called title."},
		`{"name":"a"} {}`:          {Code: apierr.CodeBadRequest, Error: "This is not JSON that can be read: there is more after its end."},
		`{"name":3}`:               {Code: apierr.CodeInvalid, Error: "name: This has to be text.", Fields: map[string]string{"name": "This has to be text."}},
		`{"size":"3"}`:             {Code: apierr.CodeInvalid, Error: "size: This has to be a number.", Fields: map[string]string{"size": "This has to be a number."}},
		`{"on":"yes"}`:             {Code: apierr.CodeInvalid, Error: "on: This has to be true or false.", Fields: map[string]string{"on": "This has to be true or false."}},
		`{"tags":{}}`:              {Code: apierr.CodeInvalid, Error: "tags: This has to be a list.", Fields: map[string]string{"tags": "This has to be a list."}},
		`{"tags":[{"color":1}]}`:   {Code: apierr.CodeInvalid, Error: "tags.0.color: This has to be text.", Fields: map[string]string{"tags.0.color": "This has to be text."}},
		`{"in":"7"}`:               {Code: apierr.CodeInvalid, Error: "in: This has to be a number.", Fields: map[string]string{"in": "This has to be a number."}},
		`{"more":[]}`:              {Code: apierr.CodeInvalid, Error: "more: This has to be a set of names and values.", Fields: map[string]string{"more": "This has to be a set of names and values."}},
		strings.Repeat(" ", 8<<20): {Code: apierr.CodeTooLarge, Error: "A request may be 7 MB at most."},
	} {
		_, failed := bind(body)
		check.Equal(t, fmt.Sprintf("%.30s", body), failed, want)
	}
}

func TestTheLongestFileGetsThroughHoweverItIsWritten(t *testing.T) {
	t.Parallel()
	body := `{"body":"` + strings.Repeat(`\u003c`, models.BodySize) + `"}`
	ask(t, "/things", body, func(c *gin.Context) {
		var into struct {
			Body string `json:"body"`
		}
		check.True(t, "it can be read", response.Bind(c, &into))
		check.Equal(t, "how long it is", len(into.Body), models.BodySize)
	})
}

func TestID(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]uint64{"/things/7": 7, "/things/0": 0, "/things/-1": 0, "/things/x": 0} {
		got := ask(t, path, "", func(c *gin.Context) {
			id, ok := response.ID(c, "id")
			check.Equal(t, path, id, want)
			check.Equal(t, path+" can be read", ok, want != 0)
		})
		check.Equal(t, path+" is refused", got.Code == http.StatusBadRequest, want == 0)
	}
}

func TestPageOf(t *testing.T) {
	t.Parallel()
	for query, want := range map[string][2]int{
		"":                    {50, 0},
		"?limit=20&offset=40": {20, 40},
		"?limit=9999":         {500, 0},
		"?limit=0&offset=-3":  {50, 0},
		"?limit=x&offset=y":   {50, 0},
	} {
		ask(t, "/things"+query, "", func(c *gin.Context) {
			limit, offset := response.PageOf(c)
			check.Equal(t, query, [2]int{limit, offset}, want)
		})
	}
}

func TestARequestWithoutALoggerHasOneAllTheSame(t *testing.T) {
	t.Parallel()
	ask(t, "/things", "", func(c *gin.Context) {
		check.Equal(t, "the logger", response.Logger(c), slog.Default())
		check.Equal(t, "the number", response.RequestID(c), "")
	})
}

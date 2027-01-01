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

package fetch

import (
	"net/http"
	"net/http/httptest"
	"time"
)

// Patience has a client wait for so long, and not for minutes.
func (c *Client) Patience(silence time.Duration) *Client {
	c.silence = silence
	return c
}

// Trust has a client take the certificate that a server of a test has.
func (c *Client) Trust(server *httptest.Server) *Client {
	c.transport.(*http.Transport).TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig
	return c
}

// Explain is what is said of an error that no test can make a network give.
var Explain = explain

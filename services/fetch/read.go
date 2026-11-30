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
	"bufio"
	"context"
	"io"
	"net/http"

	"github.com/gonetboot/netboot/apierr"
)

// Read is what is in a file that is small, such as a list. Most is how many bytes it can have at
// all, so that something else at its address does not fill the memory.
func (c *Client) Read(ctx context.Context, address string, most int64) ([]byte, error) {
	response, err := c.ask(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, refusal(response)
	}
	body := bufio.NewReader(response.Body)
	if err := whyNoFile(response, body); err != nil {
		return nil, err
	}
	text, err := io.ReadAll(io.LimitReader(body, most+1))
	if err != nil {
		return nil, broke(ctx, err)
	}
	if int64(len(text)) > most {
		return nil, apierr.Unavailable("%s sent something that is far too large.", response.Request.URL.Hostname())
	}
	return text, nil
}

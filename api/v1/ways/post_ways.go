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

package ways

import "github.com/gin-gonic/gin"

// PostWays asks every way that is on whether it works, and says it once they have answered.
func (h *Handler) PostWays(c *gin.Context) {
	h.ways.AskAll(c.Request.Context())
	h.sendAll(c)
}

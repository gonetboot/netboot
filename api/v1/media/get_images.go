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

package media

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// byHand is the images that somebody put on this server themselves, and the folder for them.
type byHand struct {
	Folder string  `json:"folder"`
	Items  []found `json:"items"` // the newest first
}

type found struct {
	Name  string    `json:"name"`
	Bytes int64     `json:"bytes"`
	At    time.Time `json:"at"`
}

// GetImages says which there are.
func (h *Handler) GetImages(c *gin.Context) {
	images, err := h.media.Store.Images()
	if err != nil {
		response.Fail(c, err)
		return
	}
	all := byHand{Folder: h.media.Store.ByHand, Items: make([]found, len(images))}
	for i, image := range images {
		all.Items[i] = found{Name: image.Name, Bytes: image.Bytes, At: image.At}
	}
	response.OK(c, all)
}

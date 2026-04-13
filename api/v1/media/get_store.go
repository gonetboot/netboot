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
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/media"
)

// offer is a system that somebody can get.
type offer struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Icon     string    `json:"icon"`
	Mirror   bool      `json:"mirror"` // It is published for servers to fetch. All else takes an image.
	Releases []release `json:"releases"`
}

type release struct {
	Version  string  `json:"version"`
	Name     string  `json:"name"`
	Codename string  `json:"codename"`
	Ended    bool    `json:"ended"`
	Template *named  `json:"template"` // its answer file, when this server has one for it
	Arches   []build `json:"arches"`
}

type build struct {
	Arch  models.Arch `json:"arch"`
	Host  string      `json:"host"`  // whoever publishes it
	Bytes int64       `json:"bytes"` // or 0, when nobody knows
}

// GetStore is all that there are. The last is for whatever else somebody has an image of.
func (h *Handler) GetStore(c *gin.Context) {
	offers, err := h.media.Offers(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]offer, len(offers))
	for i, o := range offers {
		items[i] = offer{ID: o.ID, Label: o.Label, Icon: o.Icon, Mirror: o.Mirror, Releases: make([]release, len(o.Releases))}
		for j, r := range o.Releases {
			items[i].Releases[j] = toRelease(r)
		}
	}
	response.Items(c, items)
}

func toRelease(r media.Release) release {
	sent := release{Version: r.Version, Name: r.Name, Codename: r.Codename, Ended: r.Ended, Arches: make([]build, len(r.Arches))}
	if file := r.Answers; file != nil {
		sent.Template = &named{ID: file.ID, Name: file.Name}
	}
	for i, b := range r.Arches {
		sent.Arches[i] = build{Arch: b.Arch, Host: b.Host, Bytes: b.Bytes}
	}
	return sent
}

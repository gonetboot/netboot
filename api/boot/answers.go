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

package boot

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/installs"
)

// AnswerFile is what answers the installer of a machine.
func (h *Handler) AnswerFile(c *gin.Context) {
	if text, ok := h.written(c, (*boot.Sent).AnswerFile); ok {
		say(c, http.StatusOK, text)
	}
}

// Overlay is the same for Alpine: see boot.Overlay.
func (h *Handler) Overlay(c *gin.Context) {
	text, ok := h.written(c, (*boot.Sent).AnswerFile)
	if !ok {
		return
	}
	packed, err := boot.Overlay(text)
	if err != nil {
		refuse(c, err)
		return
	}
	c.Data(http.StatusOK, "application/gzip", packed)
}

// InstallCmd is what Windows PE runs. It only asks for its answer file from there, so to ask for
// this is what an install begins with.
func (h *Handler) InstallCmd(c *gin.Context) {
	if text, ok := h.written(c, (*boot.Sent).InstallCmd); ok {
		say(c, http.StatusOK, text)
	}
}

// written gives a machine something that its installer works by, which is written for it now.
func (h *Handler) written(c *gin.Context, write func(*boot.Sent, context.Context) (string, error)) (string, bool) {
	machine, ok := h.machine(c)
	if !ok {
		return "", false
	}
	ctx := c.Request.Context()
	who := installs.Request{Machine: machine.ID, Token: machine.Token, From: address(c), Look: c.Request.Method == http.MethodHead}
	text, err := h.installs.Answer(ctx, who, func(entry *models.BootEntry) (string, error) {
		sent, err := h.sent(c, machine, entry)
		if err != nil {
			return "", err
		}
		return write(sent, ctx)
	})
	if err != nil {
		refuse(c, err)
	}
	return text, err == nil
}

// MetaData is what cloud-init has to be told, which is that this is a computer it does not
// know yet.
func (h *Handler) MetaData(c *gin.Context) {
	if machine, ok := h.machine(c); ok {
		say(c, http.StatusOK, "instance-id: netboot-"+strconv.FormatUint(machine.ID, 10)+"\n")
	}
}

// Nothing is for what cloud-init can be told and is not: all there is to say is in the answer
// file.
func (h *Handler) Nothing(c *gin.Context) {
	if _, ok := h.machine(c); ok {
		say(c, http.StatusOK, "")
	}
}

// StartWith has Windows PE run InstallCmd.
func (h *Handler) StartWith(c *gin.Context) {
	if _, ok := h.machine(c); ok {
		say(c, http.StatusOK, boot.StartWith)
	}
}

// Fetcher is the program that Windows PE fetches all the rest with.
func (h *Handler) Fetcher(c *gin.Context) {
	sent, ok := h.installing(c)
	if !ok {
		return
	}
	tools, name, err := sent.Fetcher()
	if err != nil {
		refuse(c, err)
		return
	}
	c.Header("Content-Type", "application/octet-stream")
	http.ServeFileFS(c.Writer, c.Request, tools, name)
}

// Drivers is those that Windows PE is given along: see boot.Sent.Drivers.
func (h *Handler) Drivers(c *gin.Context) {
	sent, ok := h.installing(c)
	if !ok {
		return
	}
	archive, err := sent.Drivers()
	if archive == nil {
		refuse(c, err)
		return
	}
	if err != nil {
		response.Logger(c).Warn("Windows PE is not given every driver for network cards that Windows has", "error", err)
	}
	c.Data(http.StatusOK, "application/zip", archive)
}

// installing is what a machine is sent for what it installs.
func (h *Handler) installing(c *gin.Context) (*boot.Sent, bool) {
	machine, ok := h.machine(c)
	if !ok {
		return nil, false
	}
	entry, err := h.installs.Installing(c.Request.Context(), machine.ID)
	if err != nil {
		refuse(c, err)
		return nil, false
	}
	sent, err := h.sent(c, machine, entry)
	if err != nil {
		refuse(c, err)
	}
	return sent, err == nil
}

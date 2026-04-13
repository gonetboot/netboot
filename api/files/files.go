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

// Package files is what machines fetch from here while they start: a bootloader, a kernel, a
// whole image. A machine cannot say who it is by then, so whoever may boot from this server may
// fetch all of it.
package files

import (
	"errors"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/media"
)

// Handler answers for them.
type Handler struct{ store *media.Store }

// NewHandler makes one.
func NewHandler(store *media.Store) *Handler { return &Handler{store: store} }

// RegisterRoutes adds the addresses.
func RegisterRoutes(machines *gin.RouterGroup, h *Handler) {
	machines.GET("/media/*path", h.GetFile)
	machines.HEAD("/media/*path", h.GetFile)
}

// GetFile sends one, or as much of it as is asked for. When it cannot, it says so in plain
// text, because nothing that asks for one could show a page.
func (h *Handler) GetFile(c *gin.Context) {
	file, about, err := h.open(c.Param("path"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.String(http.StatusNotFound, "There is no such file on this server.\n")
		return
	case err != nil:
		response.Logger(c).Error("a file that machines fetch cannot be read", "error", err)
		c.String(http.StatusInternalServerError, "This file cannot be read. The log of this server says why.\n")
		return
	}
	defer func() { _ = file.Close() }()

	// There are pages and scripts in the images of some systems. No browser is to take one for a
	// page of ours.
	c.Header("Content-Type", "application/octet-stream")
	// When a system is got again, another file is at the same address.
	c.Header("Cache-Control", "no-cache")
	c.Writer = &sender{ResponseWriter: c.Writer}
	http.ServeContent(c.Writer, c.Request, "", about.ModTime(), file)
}

func (h *Handler) open(name string) (*os.File, os.FileInfo, error) {
	file, err := h.store.Open(name)
	if err != nil {
		return nil, nil, err
	}
	about, err := file.Stat()
	if err != nil {
		return nil, nil, errors.Join(err, file.Close())
	}
	return file, about, nil
}

const (
	// part is as much of a file as is sent at once, in bytes, and patience is how long a machine
	// has for that. An answer has two minutes otherwise, in which few could fetch an image.
	part     = 4 << 20
	patience = 2 * time.Minute
)

// sender has the system send a file by itself, where it can do that. Gin's own writer would have
// to be handed every byte of it, which is twice the work.
type sender struct {
	gin.ResponseWriter
	sent int64
}

// Size is what the log and the metrics say that was sent.
func (s *sender) Size() int {
	return int(min(int64(max(s.ResponseWriter.Size(), 0))+s.sent, math.MaxInt))
}

// ReadFrom is what http.ServeContent sends a file with.
func (s *sender) ReadFrom(from io.Reader) (sent int64, err error) {
	s.WriteHeaderNow()
	file, left := from, int64(math.MaxInt64)
	if whole, ok := from.(*io.LimitedReader); ok {
		file, left = whole.R, whole.N // The system looks for a file behind one of these, and not behind two.
	}
	control := http.NewResponseController(s.ResponseWriter)
	for sent < left {
		_ = control.SetWriteDeadline(time.Now().Add(patience)) // What is no connection has none.
		n, err := s.send(&io.LimitedReader{R: file, N: min(left-sent, part)})
		sent += n
		if err != nil || n == 0 {
			return sent, err
		}
	}
	return sent, nil
}

func (s *sender) send(from io.Reader) (int64, error) {
	if gins, ok := s.ResponseWriter.(interface{ Unwrap() http.ResponseWriter }); ok {
		if connection, ok := gins.Unwrap().(io.ReaderFrom); ok {
			n, err := connection.ReadFrom(from)
			s.sent += n
			return n, err
		}
	}
	return io.Copy(struct{ io.Writer }{s.ResponseWriter}, from)
}

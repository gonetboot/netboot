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

// Package logs is what this server has said lately.
package logs

import (
	"time"

	"github.com/gonetboot/netboot/services/logbook"
)

// Handler answers for them.
type Handler struct{ book *logbook.Book }

// NewHandler makes one.
func NewHandler(book *logbook.Book) *Handler { return &Handler{book: book} }

type line struct {
	ID      uint64    `json:"id"`
	At      time.Time `json:"at"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
	Details string    `json:"details"`
}

type lines struct {
	Items []line `json:"items"`
	Bad   int    `json:"bad"` // how many warnings and errors there are, sent or not
}

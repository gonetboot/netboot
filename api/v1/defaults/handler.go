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

// Package defaults is what every machine is told unless something nearer to it says otherwise:
// who can log in, the time zone, and the rest that is the same everywhere. It is for operators,
// who are the ones that have machines installed.
package defaults

import "github.com/gonetboot/netboot/services/defaults"

// Handler answers for it.
type Handler struct{ defaults *defaults.Service }

// NewHandler makes one.
func NewHandler(service *defaults.Service) *Handler { return &Handler{defaults: service} }

// told is all of it, by the names that answer files know it by.
type told struct {
	Variables map[string]string `json:"variables"`
}

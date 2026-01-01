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

// Package build carries the generated artefacts that are compiled into the
// binary, and is the only hand-written file in this directory.
//
// Two things about //go:embed shape this package and are worth stating, because
// both are the kind of constraint that is discovered by a broken build rather
// than read about:
//
// The `all:` prefix is required. Without it, embed skips files beginning with
// "." or "_", which means build/spa/.gitkeep is not embedded, which means an
// empty spa directory has nothing in it to embed, which means a clean checkout
// does not compile. The .gitkeep is what keeps the directory present in git and
// `all:` is what keeps it visible to embed.
//
// An embed pattern cannot contain "..", so the generated tree has to live
// beside the package that embeds it. That is why Vite is configured to write
// into build/spa rather than into a dist directory under frontend/, and why
// both `make build` and `make run` build the SPA before the binary. //go:embed
// resolves at compile time, so getting that order wrong produces a server that
// builds cleanly and serves the interface as it was at the last SPA build —
// which is a 404 on the front page of a clean checkout, and something subtler
// on a working one: a page that loads and is simply the version it was before
// whatever you just changed.
//
// A missing interface is a supported state, not an error. Running the API
// without a UI is useful — during development, and for anyone who only wants
// the JSON — so HasSPA reports it and the router adapts rather than refusing to
// start.
package build

import (
	"embed"
	"io/fs"
)

//go:embed all:spa
var spaFS embed.FS

// SPA returns the built single-page application rooted at its index.
func SPA() (fs.FS, error) {
	return fs.Sub(spaFS, "spa")
}

// HasSPA reports whether an interface was compiled in.
//
// The test is for index.html rather than for the directory: the directory
// always exists, because .gitkeep keeps it there.
func HasSPA() bool {
	sub, err := SPA()
	if err != nil {
		return false
	}
	info, err := fs.Stat(sub, "index.html")
	return err == nil && !info.IsDir()
}

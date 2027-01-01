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

// Package build is what `make build` puts into the server.
//
// The interface is built into spa/ here and what Windows PE needs into winpe/, beside this
// file, because go:embed takes nothing from outside the folder of the package that asks for
// it. They are taken in when the server is compiled, so they have to be built first. The
// `all:` has it take .gitkeep along, without which a fresh checkout, where the folders are
// otherwise empty, would not compile.
package build

import (
	"embed"
	"io/fs"
)

//go:embed all:spa all:winpe
var embedded embed.FS

// Interface is the web interface as it was built, or an empty folder for a server that was
// compiled without it.
func Interface() fs.FS { return folder("spa") }

// WindowsPE is what a machine that installs Windows is given along, each for one processor:
// netboot-fetch-x86_64.exe and netboot-fetch-aarch64.exe. It may be empty as well.
func WindowsPE() fs.FS { return folder("winpe") }

func folder(name string) fs.FS {
	files, err := fs.Sub(embedded, name)
	if err != nil {
		panic(err) // The name of the folder is wrong, and it is written a few lines above.
	}
	return files
}

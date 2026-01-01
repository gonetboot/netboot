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

package build_test

import (
	"io/fs"
	"os"
	"testing"

	"github.com/gonetboot/netboot/build"
)

// The `all:` prefix on the embed directive is what keeps build/spa/.gitkeep
// visible to embed. Without it an empty spa directory has nothing in it, and a
// clean checkout does not compile — so this passing at all is part of what it
// checks.
func TestSPAIsAlwaysEmbeddable(t *testing.T) {
	sub, err := build.SPA()
	if err != nil {
		t.Fatalf("SPA() = %v; the embedded tree is unusable", err)
	}
	if sub == nil {
		t.Fatal("SPA() returned a nil FS")
	}
}

// A missing interface is a supported state, not an error: running the API
// without a UI is useful during development and for anyone who only wants the
// JSON.
func TestHasSPAMatchesWhatWasBuilt(t *testing.T) {
	got := build.HasSPA()

	sub, err := build.SPA()
	if err != nil {
		t.Fatalf("SPA() = %v", err)
	}
	info, statErr := fs.Stat(sub, "index.html")
	want := statErr == nil && !info.IsDir()

	if got != want {
		t.Fatalf("HasSPA() = %v but index.html present = %v", got, want)
	}

	// CI sets this for the one job that builds the SPA first, so a broken embed
	// fails there instead of passing everywhere as "no UI, as expected".
	if os.Getenv("REQUIRE_UI_BUILD") != "" && !got {
		t.Fatal("REQUIRE_UI_BUILD is set but no interface was embedded")
	}
}

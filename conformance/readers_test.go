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
//go:build conformance

package conformance

import (
	"os/exec"
	"sync"
	"testing"
)

// readers is the image with the tools that the makers of the installers have for looking at an
// answer file.
var readers = sync.OnceValues(func() (string, error) {
	const name = "netboot-conformance-readers"
	return name, inProject(nil, "docker", "build", "-q", "-t", name, "conformance/readers")
})

// TestReaders has the installers' own tools look at every file that can be put together on the
// page of a template: each setting with each choice, for a machine that nothing is said about and
// for one that all is. An install tries one file in minutes, and this a thousand in seconds. It
// sees what an installer would refuse, and not what one makes of the rest.
func TestReaders(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("those tools are in a container, for which this takes Docker")
	}
	t.Parallel()
	image, err := readers()
	if err != nil {
		t.Fatal(err)
	}
	files := t.TempDir()
	if err := inProject([]string{"WORKBENCH_FILES=" + files}, "go", "test", "-count=1", "-run", "TestWhatIsPutIntoAFileCanBeRead", "./services/library"); err != nil {
		t.Fatal(err)
	}
	said, err := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--network", "none", "-v", files+":/files:ro", image).CombinedOutput()
	if err != nil {
		t.Errorf("not every file can be read: %v", err)
	}
	t.Logf("%s", said)
}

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
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/gonetboot/netboot/testsupport/check"
)

// TestDatabases asks which versions of the database servers their makers still look after. The
// server's tests run on every one of them: the newest is in docker-compose.yml, and test.yml has
// the others. The node of a cluster has one of those.
func TestDatabases(t *testing.T) {
	t.Parallel()
	var tests struct {
		Jobs struct {
			Databases struct {
				Strategy struct{ Matrix struct{ Database []string } }
			}
		}
	}
	var newest struct {
		Services map[string]struct{ Image string }
	}
	for file, into := range map[string]any{"../.github/workflows/test.yml": &tests, "../docker-compose.yml": &newest} {
		check.OK(t, yaml.Unmarshal(check.Must[[]byte](t)(os.ReadFile(file)), into))
	}
	others := tests.Jobs.Databases.Strategy.Matrix.Database
	tested := slices.Clone(others)
	for _, one := range newest.Services {
		if version, found := strings.CutPrefix(one.Image, "mariadb:${GALERA_VERSION:-"); found {
			image := "mariadb:" + strings.TrimSuffix(version, "}")
			check.True(t, image+" of the cluster is one of those", slices.Contains(others, image))
			continue
		}
		image, _, _ := strings.Cut(one.Image, "-") // such as postgres:19-alpine
		tested = append(tested, image)
	}

	for image, name := range map[string]string{"postgres": "postgresql", "mysql": "mysql", "mariadb": "mariadb"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var says struct {
				Result struct {
					Releases []struct {
						Name  string
						IsLTS bool
						IsEOL bool
					}
				}
			}
			text := check.Must[string](t)(read("https://endoflife.date/api/v1/products/" + name + "/"))
			check.OK(t, json.Unmarshal([]byte(text), &says))
			check.True(t, "there are some", len(says.Result.Releases) > 0)
			for _, release := range says.Result.Releases {
				version := image + ":" + release.Name
				// Of PostgreSQL every version is looked after for five years, and none is called that.
				long := release.IsLTS || name == "postgresql"
				if release.IsEOL && slices.Contains(others, version) {
					t.Errorf("%s has come to its end. test.yml and README.md do not have to name it any more", version)
				}
				if !release.IsEOL && long && !slices.Contains(tested, version) {
					t.Errorf("%s is still looked after, and nothing is tested on it. test.yml should name it", version)
				}
			}
		})
	}
}

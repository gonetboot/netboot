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

package settings

// HTTPSValues is how the pages come over HTTPS, beside plain HTTP that machines go on with.
type HTTPSValues struct {
	On bool

	// Addr is where, and nothing is the port that browsers go to by themselves.
	Addr string

	// Redirect is whether a browser that comes for a page over plain HTTP is sent there.
	Redirect bool

	// Certificate is PEM, with those of its chain after it, and Key is what belongs to it.
	Certificate string
	Key         Secret
}

var (
	// HTTPS is what of it is said by hand.
	HTTPS = Section{
		turned("https_enabled", func(v *Values) *bool { return &v.HTTPS.On }),
		{
			"https_addr",
			func(v *Values, text string) (err error) { v.HTTPS.Addr, err = readListen(text); return err },
			func(v Values) string { return v.HTTPS.Addr },
		},
		turned("https_redirect", func(v *Values) *bool { return &v.HTTPS.Redirect }),
	}

	// HTTPSKey is what it is encrypted with. The two are only ever saved together.
	HTTPSKey = Section{
		block("https_certificate", func(v *Values) *string { return &v.HTTPS.Certificate }),
		secretly("https_private_key", func(v *Values) *Secret { return &v.HTTPS.Key }),
	}
)

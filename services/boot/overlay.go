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
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"time"
)

// Overlay is an answer file as Alpine can be told to fetch it. What Alpine starts over the
// network has no installer that reads one. It does unpack an overlay over itself before
// anything runs, so the file is a script in there that is run when it has started.
//
// An overlay is mostly all that somebody has set up, and then says what runs. This one is not,
// and has to have .default_boot_services in it, or nothing would run that runs without it.
func Overlay(script string) ([]byte, error) {
	var packed bytes.Buffer
	zip := gzip.NewWriter(&packed)
	archive := tar.NewWriter(zip)
	var wrong []error
	made := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC) // so the same answers make the same overlay
	for _, h := range []tar.Header{
		{Name: "etc/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "etc/.default_boot_services", Typeflag: tar.TypeReg, Mode: 0o644},
		{Name: "etc/local.d/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "etc/local.d/netboot-install.start", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(script))},
		{Name: "etc/runlevels/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "etc/runlevels/default/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "etc/runlevels/default/local", Typeflag: tar.TypeSymlink, Mode: 0o777, Linkname: "/etc/init.d/local"},
	} {
		h.ModTime = made
		wrong = append(wrong, archive.WriteHeader(&h))
		if h.Size > 0 {
			_, err := archive.Write([]byte(script))
			wrong = append(wrong, err)
		}
	}
	wrong = append(wrong, archive.Close(), zip.Close())
	return packed.Bytes(), errors.Join(wrong...)
}

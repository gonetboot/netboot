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

package images_test

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

func editions(t testing.TB, files map[string]string) []images.Edition {
	t.Helper()
	return check.Must[[]images.Edition](t)(images.Editions(openPath(t, unpacked(t, files))))
}

var windowsServer = []images.Edition{
	{Number: 1, Key: "ServerStandardCore", Title: "Windows Server 2025 Standard (Server Core)"},
	{Number: 2, Key: "ServerStandard", Title: "Windows Server 2025 Standard (Desktop Experience)"},
	{Number: 3, Key: "ServerDataCenterCore", Title: "Windows Server 2025 Datacenter (Server Core)"},
	{Number: 4, Key: "ServerDataCenter", Title: "Windows Server 2025 Datacenter (Desktop Experience)"},
}

func TestAnImageOfWindowsSaysWhatItCanInstall(t *testing.T) {
	t.Parallel()
	check.Equal(t, "in a folder", editions(t, windows(disc.WindowsServer)), windowsServer)
	in := open(t, disc.UDF{Extent: 2048}.Image(windows(disc.WindowsServer)))
	check.Equal(t, "in an image, over several pieces", check.Must[[]images.Edition](t)(images.Editions(in)), windowsServer)
	check.Equal(t, "in the smaller file that some have", editions(t, map[string]string{"sources/install.esd": disc.WIM(disc.WindowsServer)}), windowsServer)
}

func TestAnEditionIsCalledByWhatItsImageSays(t *testing.T) {
	t.Parallel()
	got := editions(t, windows(`<WIM>`+
		`<IMAGE INDEX="1"><NAME>Golden</NAME></IMAGE>`+
		`<IMAGE INDEX="2"><NAME>Silver</NAME><FLAGS>ServerStandard</FLAGS></IMAGE>`+
		`<IMAGE INDEX="3"><NAME>Bronze</NAME><FLAGS>serverstandard</FLAGS><DISPLAYNAME>Our Bronze</DISPLAYNAME></IMAGE>`+
		`<IMAGE INDEX="4"></IMAGE>`+
		`<IMAGE INDEX="5"><NAME>A Core of our own</NAME><WINDOWS><INSTALLATIONTYPE>Server Core</INSTALLATIONTYPE></WINDOWS></IMAGE>`+
		`</WIM>`))
	check.Equal(t, "what it can install", got, []images.Edition{
		{Number: 1, Key: "Golden", Title: "Golden"},
		{Number: 2, Key: "Silver", Title: "Silver"}, // the word for its edition is not its alone
		{Number: 3, Key: "Bronze", Title: "Our Bronze"},
		{Number: 4, Key: "4", Title: "Image 4"},
		{Number: 5, Key: "A Core of our own", Title: "A Core of our own"},
	})
}

func TestWhatIsNoImageOfWindowsInstallsNothing(t *testing.T) {
	t.Parallel()
	check.Equal(t, "an empty folder", editions(t, nil), []images.Edition(nil))
	check.Equal(t, "Linux", editions(t, install), []images.Edition(nil))
	check.Equal(t, "a WIM with nothing in it", len(editions(t, windows("<WIM></WIM>"))), 0)
}

func TestABrokenFileOfWindowsImagesIsRefused(t *testing.T) {
	t.Parallel()
	good := disc.WIM(disc.WindowsServer)
	put := func(at int, value uint64) string {
		wim := []byte(good)
		binary.LittleEndian.PutUint64(wim[at:], value)
		return string(wim)
	}
	for _, broken := range []struct{ wim, why string }{
		{"", "it is too short"},
		{good[:207], "it is too short"},
		{strings.Repeat("x", 300), "it is not a file of Windows images"},
		{put(72, 3<<30), "3221225472 bytes describe it"},
		{put(80, 1<<63), "which cannot be"},
		{put(80, 1<<40), "the image ends too early"},
		{good[:len(good)-2], "the image ends too early"},
		{disc.WIM("<WIM><IMAGE>"), "makes no sense"},
		{disc.WIM(`<WIM><IMAGE INDEX="one"/></WIM>`), "makes no sense"},
		{disc.WIM("<WIM>" + strings.Repeat("<IMAGE/>", 1001) + "</WIM>"), "it has 1001 images"},
	} {
		_, err := images.Editions(openPath(t, unpacked(t, map[string]string{"sources/install.wim": broken.wim})))
		check.Fails(t, err, "read sources/install.wim", broken.why)
	}

	image := disc.Windows.Image(map[string]string{"sources/install.wim": good})
	_, err := images.Editions(open(t, image[:len(image)-2048]))
	check.Fails(t, err, "the image ends too early")
}

func TestAChoiceFindsItsEdition(t *testing.T) {
	t.Parallel()
	for chosen, want := range map[string]int{
		"ServerDataCenter": 4, "serverdatacentercore": 3, " ServerStandardCore ": 1, "2": 2,
	} {
		found, ok := images.FindEdition(windowsServer, chosen)
		check.True(t, chosen+" is found", ok)
		check.Equal(t, chosen, found, windowsServer[want-1])
	}
	for _, chosen := range []string{"", "0", "5", "Datacenter", "Windows Server 2025 Datacenter (Server Core)"} {
		_, ok := images.FindEdition(windowsServer, chosen)
		check.True(t, chosen+" is not found", !ok)
	}
	// What a choice is kept as counts for more than a number.
	found, _ := images.FindEdition([]images.Edition{{Number: 1, Key: "One"}, {Number: 2, Key: "1"}}, "1")
	check.Equal(t, "an edition that is called by a number", found.Number, 2)
}

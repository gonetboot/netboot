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

package variables

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/crypto/ssh"
)

// DiskTypes is where a disk to install onto can be looked for. Auto is everywhere.
var DiskTypes = []string{"auto", "nvme", "scsi", "virtio", "xen", "emmc"}

// known is the variables that Netboot can make something of. Each gives its value as it is
// kept, and the rest of a sentence that begins with its name when that cannot be one.
var known = map[string]func(value string) (kept, why string){
	"disk":            disk,
	"disk_passphrase": shaped(`^[^\n]*[^\n\\]$`, "is a passphrase on one line, which does not end with a backslash."),
	"disk_type":       oneOf(DiskTypes...),
	"filesystem": func(value string) (string, string) {
		return shaped(`^[a-z][a-z0-9]*$`, "is the name of a filesystem, such as xfs, ext4 or btrfs.")(strings.ToLower(value))
	},
	"firmware": oneOf("uefi", "bios"),
	"locale": shaped(`^([A-Za-z]{2,3}|C)([_-][A-Za-z0-9]+)*(\.[A-Za-z0-9-]+)?(@[A-Za-z0-9]+)?$`,
		"is a language and a country, such as en_US.UTF-8."),
	"ntp_server":            shaped(`^[A-Za-z0-9:][A-Za-z0-9:._-]*$`, "is the name or the address of one time server, such as time.example.com."),
	"packages":              packages,
	"root_authorized_keys":  publicKeys,
	"root_password_crypted": hash,
	"user_password_crypted": hash,
	"timezone": func(value string) (string, string) {
		return shaped(`^[A-Za-z0-9_+-]+(/[A-Za-z0-9_+-]+)*$`, "is the name of a time zone, such as Europe/Berlin.")(Zone(value))
	},
	"ubuntu_pro_token": shaped(`^C[1-9A-HJ-NP-Za-km-z]{23,29}$`, "is the token of a subscription to Ubuntu Pro, which begins with a C and has 24 to 30 letters and digits."),
	"windows_disk":     shaped(`^[0-9]{1,3}$`, "is a disk by its number, as Windows Setup counts them. The first is 0."),
	"windows_timezone": shaped(`^[^\n/]+$`, "is the name that Windows has for a time zone, such as W. Europe Standard Time."),
	"windows_product_key": func(value string) (string, string) {
		return shaped(`^[0-9A-Z]{5}(-[0-9A-Z]{5}){4}$`, "is five times five letters and digits, with a hyphen between them.")(strings.ToUpper(value))
	},
}

// hash is what is kept of a password. Whoever sends the password itself hears of it before it
// is served to machines in the clear.
var hash = shaped(`^\$[0-9a-z]+\$[^\s:]+$`, "is the hash of a password, and not the password. This makes one: openssl passwd -6")

var packageName = regexp.MustCompile(`^[A-Za-z0-9@^.+_:/=~*-]+$`)

// packages is their names with a blank between them, whatever somebody has put there. A comma or
// a line break in the wrong place would have an installer look for a package that nobody makes.
func packages(value string) (string, string) {
	all := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	for _, one := range all {
		if !packageName.MatchString(one) {
			return value, "is the names of packages, with blanks between them, such as htop vim."
		}
	}
	return strings.Join(all, " "), ""
}

func shaped(shape, why string) func(string) (string, string) {
	pattern := regexp.MustCompile(shape)
	return func(value string) (string, string) {
		if !pattern.MatchString(value) {
			return value, why
		}
		return value, ""
	}
}

func oneOf(values ...string) func(string) (string, string) {
	last := len(values) - 1
	why := "is " + strings.Join(values[:last], ", ") + " or " + values[last] + "."
	return func(value string) (string, string) {
		value = strings.ToLower(value)
		if !slices.Contains(values, value) {
			return value, why
		}
		return value, ""
	}
}

var diskName = regexp.MustCompile(`^/dev/[A-Za-z0-9/#+.:=@_-]+$`)

// disk is a disk by the name that Linux has for it, of which sda will do.
func disk(value string) (string, string) {
	if !strings.HasPrefix(value, "/") {
		value = "/dev/" + value
	}
	if !diskName.MatchString(value) {
		return value, "is the name of a disk, such as /dev/sda or one under /dev/disk/by-id."
	}
	return value, ""
}

// publicKeys is a key to a line. With anything else among them nobody might be able to log in.
// And what is pasted by mistake is the other half, which must not leave its owner's computer.
func publicKeys(value string) (string, string) {
	if strings.Contains(value, "PRIVATE KEY") {
		return "", "has a private key in it, which nobody else may ever have. The public one is in the file that ends in .pub."
	}
	var keys []string
	for line := range strings.SplitSeq(value, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line)); err != nil {
			return value, "is public SSH keys, one to a line, as they are in the files that end in .pub."
		}
		keys = append(keys, line)
	}
	return strings.Join(keys, "\n"), ""
}

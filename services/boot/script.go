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
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/variables"
)

// Script is what iPXE is sent, which is where every boot begins.
func (s *Sent) Script(ctx context.Context) (string, error) {
	if s.Entry.Lacks() != nil {
		return "", apierr.Invalid("%s is not finished, and cannot be started.", s.Entry.Name)
	}
	if s.Answers.Installs() {
		if err := s.installs(ctx); err != nil {
			return "", err
		}
	}
	lines := []string{"#!ipxe", "# " + plain(s.Machine.Name+" via "+s.Entry.Name)}
	switch s.Entry.Method {
	case models.MethodLinux:
		cmdline, err := s.cmdline(ctx)
		if err != nil {
			return "", err
		}
		lines = append(lines, s.linux(cmdline)...)
	case models.MethodWindows:
		lines = append(lines, s.windowsPE()...)
	case models.MethodImage:
		lines = append(lines, "sanboot "+s.at(s.Entry.Image)+s.orSays())
	default:
		// This is for what the others cannot say, so nothing is put in it or after it.
		text, err := s.fill(ctx, "The script of "+s.Entry.Name, s.Entry.Script)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(text) + "\n", nil
	}
	return strings.Join(lines, "\n") + "\n", nil
}

// installs refuses an install whose installer would ask in vain later on.
func (s *Sent) installs(ctx context.Context) error {
	if _, err := s.AnswerFile(ctx); err != nil || s.Entry.Method != models.MethodWindows {
		return err
	}
	if _, err := s.InstallCmd(ctx); err != nil || s.Entry.Files["netboot-fetch.exe"] != "" {
		return err
	}
	_, _, err := s.Fetcher()
	return err
}

// linux starts a kernel. iPXE hands it all the initrds as one, in the order they come in.
//
// A kernel older than 5.8 that is started from UEFI finds them only by a name on its command
// line, and stops without one: that is all of EL8, and Ubuntu 20.04. initrd.magic is what
// iPXE has them under. Others make nothing of it.
//
// BOOTIF is which network card the machine has booted over, as PXELINUX has always said it. An
// installer that is not told takes the first card it finds, which may well lead nowhere.
//
// The shim is only fetched where Secure Boot is on. An iPXE that is older than the command for it
// goes on without.
func (s *Sent) linux(cmdline string) []string {
	kernel := "kernel " + s.at(s.Entry.Kernel)
	if len(s.Entry.Initrds) > 0 && !strings.Contains(" "+cmdline, " initrd=") {
		kernel += " initrd=initrd.magic"
	}
	if !strings.Contains(" "+cmdline, " BOOTIF=") {
		kernel += " BOOTIF=01-${netX/mac:hexhyp}"
	}
	if cmdline != "" {
		kernel += " " + cmdline
	}
	lines := []string{kernel}
	for _, initrd := range s.Entry.Initrds {
		lines = append(lines, "initrd "+s.at(initrd))
	}
	if s.Entry.Shim != "" {
		lines = append(lines, "shim "+s.at(s.Entry.Shim)+" ||")
	}
	return append(lines, "boot"+s.orSays())
}

// orSays has iPXE tell this server that nothing started, and why, once a command has come back.
// It is told in turn what to do then. That is mostly for firmware with Secure Boot on: it refuses
// what nobody has signed that it trusts, and nobody else would ever know.
func (s *Sent) orSays() string {
	return " || chain " + s.base + "/install/" + s.Machine.Token + "/refused?secure=${efi/SecureBoot}&error=${errno}"
}

// cmdline is what a kernel is told, by all who have a say in it. Each part is filled in by
// itself, so that a mistake is said to be of the right one.
func (s *Sent) cmdline(ctx context.Context) (string, error) {
	parts := []struct{ what, text string }{{"The kernel command line of " + s.Entry.Name, s.Entry.Cmdline}}
	if group := s.Machine.Group; group != nil {
		parts = append(parts, struct{ what, text string }{"What " + group.Name + " adds to the kernel command line", group.Cmdline})
	}
	parts = append(parts, struct{ what, text string }{"What " + s.Machine.Name + " adds to the kernel command line", s.Machine.Cmdline})

	lines := make([]string, len(parts))
	for i, part := range parts {
		text, err := s.fill(ctx, part.what, part.text)
		if err != nil {
			return "", err
		}
		words := strings.Fields(text)
		if !s.Answers.Installs() {
			// An installer that is sent to answers that are not there stops at that. One that
			// is told of none asks whoever is in front of it.
			words = slices.DeleteFunc(words, func(word string) bool { return strings.Contains(word, s.answersAt()) })
		}
		// What a line of a script has after it is another command, so one is all this may be.
		lines[i] = strings.Join(words, " ")
	}
	return variables.JoinCmdline(lines...), nil
}

// OwnDisk is a script that says why, and has a machine go on to its own disk. That is for its
// firmware to find, which knows where it is: a guess at the number of a drive is wrong on
// many machines.
//
// It ends as if it had failed. After a program that ends well, UEFI shows its menu and waits for
// somebody, and only after one that does not it goes on to the next that it can start. To a BIOS
// it is all the same.
func OwnDisk(why string) string {
	return "#!ipxe\necho Netboot: " + plain(why) + "\nexit 1\n"
}

// Trouble is the same for something that whoever stands in front of the machine should read.
// It waits ten seconds, or for a key.
func Trouble(why string) string {
	return "#!ipxe\necho Netboot: " + plain(why) + "\nprompt --timeout 10000 ||\nexit 1\n"
}

// typed is what is on every keyboard for what is not on every console.
var typed = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "…", "...", "–", "-", "—", "-", "${", "$ {")

// plain is text for iPXE to show as it is, on one line. It knows no quotes: what is between
// two blanks is a word, and some words end a command or begin a comment.
func plain(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, typed.Replace(text))
	words := strings.Fields(text)
	for i, word := range words {
		if word == "&&" || word == "||" || word == ";" || word[0] == '#' {
			words[i] = `"` + word + `"`
		}
	}
	return strings.Join(words, " ")
}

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

// The images of Windows are those that somebody has to have: Microsoft lets nobody fetch one without
// asking them something first. They have to be called Windows-Server-2025-x86_64.iso, and so on.
//
// QEMU 11.1 stops at “Bad CPIO magic” when Windows PE is started by a BIOS. Those from 8.2 to 10.0
// do not, and 11.2 does not either.

// about is where Windows writes down what it is, and these are two of the things.
const (
	about        = `"HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion"`
	whichEdition = "reg query " + about + " /v EditionID"
	whichKind    = "reg query " + about + " /v InstallationType"
)

// directivesOfWindows are all those that change something which it can be asked about afterwards.
// It stops at its first start at a setting that it cannot read, so that somebody can sign in is
// most of the proof. The domain is that of the network that its address is on, where nobody
// answers for it: Windows tries to join and goes on without.
var directivesOfWindows = []placed{
	{"owner", map[string]string{"owner": "Conformance", "organisation": "A laboratory"}},
	{"local-account", nil},
	{"auto-logon", nil},
	{"join-domain", nil},
	{"remote-desktop", nil},
	{"winrm", nil},
	{"server-manager", nil},
	{"power-plan", nil},
	{"no-error-reporting", nil},
	{"no-activation", nil},
	{"setup-command", nil},
	{"first-logon-command", nil},
}

// forDirectives are the variables that those read. The edition is one with a desktop, where all
// of them mean something.
var forDirectives = map[string]string{
	"windows_image": "ServerDataCenter", "windows_timezone": "GMT Standard Time", "windows_user_password": "Conformance-Ops-4821!",
	"windows_join_user": "joiner", "windows_join_password": "Conformance-Join-4821!",
}

var whatThoseDo = []question{
	{"owner", "reg query " + about + " /v RegisteredOwner", "Conformance"},
	{"organisation", "reg query " + about + " /v RegisteredOrganization", "A laboratory"},
	{"Remote Desktop", `reg query "HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server" /v fDenyTSConnections`, "0x0"},
	{"Remote Desktop, which is to ask who it is first", `reg query "HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server\WinStations\RDP-Tcp" /v UserAuthentication`, "0x1"},
	{"firewall, which is to let Remote Desktop through", inPowerShell("(Get-NetFirewallRule -Name RemoteDesktop-UserMode-In-TCP).Enabled"), "True"},
	{"WinRM", inPowerShell("(Test-WSMan -ComputerName localhost).ProductVendor"), "Microsoft Corporation"},
	{"Server Manager", `reg query HKLM\SOFTWARE\Microsoft\ServerManager /v DoNotOpenServerManagerAtLogon`, "0x1"},
	{"power plan", "powercfg /getactivescheme", "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c"},
	{"error reports", `reg query "HKLM\SOFTWARE\Microsoft\Windows\Windows Error Reporting" /v Disabled`, "0x1"},
	{"command while it was set up", `type C:\Windows\Temp\netboot-setup.txt`, "set up"},
	{"account ops", "net user ops", "*Administrators"},
	{"command at the first sign-in", `type C:\Windows\Temp\netboot-first-sign-in.txt`, "signed in"},
	{"signing in by itself, which is to be over", `reg query "HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon" /v AutoLogonCount`, "0x0"},
	// Wherever it writes that down: in the logs of its setup, or in one of its own.
	{"domain", `findstr /s /i /m "` + domain + `" C:\Windows\Panther\*.log C:\Windows\debug\*.log`, ".log"},
}

// inPowerShell is a question for what only that knows. Some of its commands draw how far they are,
// and fail at that where there is nothing to draw on.
func inPowerShell(command string) string {
	return `powershell -NoProfile -Command "$ProgressPreference='SilentlyContinue'; ` + command + `"`
}

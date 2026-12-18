# Changelog

Entries use the Prometheus format. Each release heading is `## <version> / <date>`
and must match the VERSION file when develop is merged into master.

Each entry is one line, starting with one of these tags:
- `[CHANGE]` is anything a user must act on (breaking).
- `[FEATURE]` is new capability.
- `[ENHANCEMENT]` improves existing capability.
- `[BUGFIX]` fixes a bug.

Only write changes a user will notice. Internal changes appear in the generated
release notes from pull request labels, not here.

## main / unreleased

* [FEATURE] A server that boots and installs machines over the network, with its web interface in one binary.
* [FEATURE] Accounts for viewers, operators and admins, with API tokens for scripts.
* [FEATURE] Settings that an admin changes on a page while the server runs, and what it has logged lately on another.
* [FEATURE] A log that always has what machines did while they booted, step by step. How much else is in it is a setting, and whether web requests are is another.
* [FEATURE] Networks with a map of their addresses, which shows who has which and which are free.
* [FEATURE] Boot entries that say what machines can boot: a Linux installer, Windows, an ISO image or an iPXE script, with the answer file and the variables that install it by itself.
* [FEATURE] Boot scripts and filled-in answer files for each machine, which can be read before anything is saved. Ones to start from come with it, for Debian, Ubuntu, the Red Hat family, openSUSE, Alpine, Arch and Windows.
* [FEATURE] Install defaults: who can log in to the machines, their time zone, language and keyboard, said once for all of them. Of a password for Linux only a hash is kept.
* [FEATURE] Machines that ask to boot find the server: it answers TFTP and, once an admin turns that on, DHCP, beside the DHCP server of a network or in place of one.
* [FEATURE] The pages can come over HTTPS, with a certificate that Netboot makes or with your own.
* [FEATURE] Machines can have a port for themselves, with what they fetch over plain HTTP and nothing else, so that the pages can be behind HTTPS. Whoever opens it in a browser can be sent to them.
* [FEATURE] Secure Boot can stay on: machines are sent an iPXE that is signed for it, and Windows and most of Linux install with nothing to set. One whose firmware refuses to start something says why, on its screen and on its page.
* [FEATURE] A machine can be installed again with nobody in front of it, with UEFI too: whatever is installed, it goes on asking Netboot before it starts from its disk.
* [FEATURE] Groups of machines that boot the same: what they boot, their disk, kernel options and variables are set in one place, all of them can be installed again at once, and what happened to them lately is on the page.
* [FEATURE] Systems for machines to boot, got on one page: most of Linux from its own mirrors, and Windows, Red Hat or anything else from an image that somebody uploads, that is at an address or that is on the server already. Each comes with its boot entry and its answer file.
* [FEATURE] Older versions of most systems, for whoever still needs them. Each version says when its end of life is, or was.
* [FEATURE] New systems, and new versions of them, without a new Netboot: a button on the Media page gets the newest list of what there is, and what is new in it can be installed at once.
* [FEATURE] Drivers that Windows does not have itself, such as virtio, added on a page out of a ZIP, an ISO or their own files. Every Windows that is installed gets the right ones.
* [FEATURE] Answer files, and the snippets they share, written on a page that knows their formats: it puts a setting where it belongs, says what an installer would trip over, and shows what a machine would be sent before anything is saved.
* [FEATURE] A group of machines, or one of them, can have an answer file of its own for a system. The one of the machine counts more than the one of its group, and that more than the one that the boot entry comes with.
* [FEATURE] Signing in with the account that people have already: with their password of an LDAP directory or Active Directory, or at an OpenID Connect or SAML provider. An admin sets that up on pages, says which groups may do what, and tries it before anybody relies on it.
* [FEATURE] Machines, added one at a time, from a list, or from those that asked to boot, each with what it boots, its addresses and settings of its own. One page shows how all of them are doing and has many of them install, move or go at once. The page of one follows its install, and says what to do when that stops.
* [FEATURE] Every network card of a machine is set up in the installed system as its page says, by IPv4 and by IPv6. What came in over one that has a gateway is answered over that one.
* [FEATURE] Installs on networks that lead nowhere: Debian, Ubuntu and the Red Hat family install from an image on the server and nothing else, and no installer stops to ask for a gateway or a name server.
* [FEATURE] An overview of what installs right now, which machines need somebody and which asked to boot and are not known yet, and all that happened, day by day, for 90 days.
* [FEATURE] A new server leads through its first day, from the bootloaders to the first machine that installs itself.
* [FEATURE] The menu says what is meant to run on the server and does not, and which bootloaders are missing, with a way to try again.
* [FEATURE] A search at the head of the pages that finds a machine by a part of its name, its MAC or its address, and groups, networks, boot entries, answer files and settings by their names. The `/` key goes to it.
* [FEATURE] Metrics of how the machines are doing, how installs ended, and whether TFTP and DHCP run.
* [FEATURE] A guide in each release to setting it up on Linux, macOS, FreeBSD and Windows and in Docker, with examples for HAProxy, nginx, Caddy, Apache and Traefik in front of it.
* [FEATURE] The inventory as a file: `netboot export` writes it as YAML, and `netboot apply` has a server be what a file says, and can say first what that would change. No machine installs because of a file, unless you say that it may.
* [FEATURE] A reference of all that a script can ask the server, on a page and in `docs/api.md`. Each example is there as a command, with the address of the server in it.
* [FEATURE] What somebody has not saved yet stays on the page when their session ends, until they are signed in again.

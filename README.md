<div align="center">

<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/gonetboot/netboot/develop/.github/readme-banner-dark.svg">
    <img alt="Netboot" src="https://raw.githubusercontent.com/gonetboot/netboot/develop/.github/readme-banner-light.svg" width="356">
  </picture>
</p>

[![GitHub Actions Workflow Status](https://img.shields.io/github/actions/workflow/status/gonetboot/netboot/test.yml?style=for-the-badge&color=22C55E)](https://github.com/gonetboot/netboot/actions/workflows/test.yml)
[![GitHub Release](https://img.shields.io/github/v/release/gonetboot/netboot?style=for-the-badge&color=22C55E)](https://github.com/gonetboot/netboot/releases/latest)
[![Docker Pulls](https://img.shields.io/docker/pulls/gonetboot/netboot?style=for-the-badge&color=1D63ED)](https://hub.docker.com/r/gonetboot/netboot)
[![Docker Image Size](https://img.shields.io/docker/image-size/gonetboot/netboot/latest?style=for-the-badge&color=1D63ED)](https://hub.docker.com/r/gonetboot/netboot)
[![OpenSSF Scorecard](https://img.shields.io/ossf-scorecard/github.com/gonetboot/netboot?style=for-the-badge&label=OpenSSF)](https://scorecard.dev/viewer/?uri=github.com/gonetboot/netboot)
[![License](https://img.shields.io/badge/license-Apache%202-g?style=for-the-badge&color=8B5CF6)](LICENSE)

Boots and installs Linux and Windows over the network, on bare metal and virtual machines.

</div>

---

> [!WARNING]
> Early development. Nothing is released yet.

One program with its web interface in it. It keeps what it knows in a file, or in
PostgreSQL, MySQL or MariaDB. It is tested with every version of these that its makers still
support: PostgreSQL from 15 on, MySQL from 8.4 on, and MariaDB from 10.11 on.

## Install

### Docker

```bash
docker run --detach --name netboot --network host --volume netboot:/data gonetboot/netboot
```

On the host's own network, because a machine that has no address yet asks everybody
on its network, and that reaches no container with a network of its own. For only a
look, `--publish 8080:8080` in its place will do.

### Binary

The [releases](https://github.com/gonetboot/netboot/releases) have one for Linux,
macOS, FreeBSD and Windows. `sha256sums.txt` says whether it came through whole, and
`gh attestation verify <file> --repo gonetboot/netboot` whether it was built from this repository.
[The guide to setting it up](.deploy/README.md) has the commands that make a service of it
on each of them. It is in each release as well, in the folder `examples`.

For only a look, start it as it is. Machines ask on ports that not everybody may listen on,
so on Linux, and not as root, the file has to be allowed to once:

```bash
sudo setcap cap_net_bind_service=+ep netboot
```

Then open <http://localhost:8080>.

## What it installs

Choose a system on the Media page. Netboot fetches it, and makes a boot entry of it with an
answer file, so that a machine which gets that one installs itself. A group of machines can have
another answer file for the same system, and so can one machine, whose own counts most.

| | | |
|---|---|---|
| Debian | 10, 11, 12, 13 | x86_64, aarch64, and i386 for 11 and 12 |
| Ubuntu Server | 20.04, 22.04, 24.04, 26.04 | x86_64, aarch64 |
| Rocky Linux, AlmaLinux | 8, 9, 10 | x86_64, aarch64 |
| CentOS Stream | 8, 9, 10 | x86_64, aarch64 |
| CentOS Linux | 7 | x86_64 |
| Fedora Server | 43, 44, 45 | x86_64, aarch64 |
| openSUSE Leap | 16.0, 16.1 | x86_64, aarch64 |
| Alpine Linux | 3.21, 3.22, 3.23, 3.24, 3.25 | x86_64, aarch64 |
| Arch Linux | | x86_64 |
| Red Hat Enterprise Linux | 8, 9, 10 | x86_64, aarch64 |
| Windows Server | 2019, 2022, 2025 | x86_64 |
| Windows | 10, 11 | x86_64, and 11 for aarch64 |

Some of these are past their end of life, or soon will be. The Media page has the day for each
version, and says so of what is here too.

The last three need an image from you, because Red Hat and Microsoft let nobody else fetch
theirs. The others come from their own mirrors, or out of an image too.

All of them install on machines with a BIOS and on those with UEFI, which is what Microsoft
[asks for](https://learn.microsoft.com/en-us/windows/whats-new/windows-11-requirements) with
Windows 11, and most of them [with Secure Boot on](#secure-boot).
[Tests](CONTRIBUTING.md#real-machines) do all of that on virtual machines, with the ones that
come from a mirror, Red Hat Enterprise Linux, Windows Server and Windows 11. They sign in on each,
and see whether it is what its answer file says. Windows 10 has not been through that yet.

New versions of these come out more often than Netboot does. “Check for new systems” on the Media
page gets [the newest list](https://github.com/gonetboot/manifest) of them, and what is new in it can
be installed at once. Netboot asks for that list when somebody presses this, and at no other time.

Windows is installed by a small Windows, which has fewer drivers for network cards. Netboot gives
it those of the Windows that it installs, and vmxnet3 of VMware is one from Windows Server 2022
on. What neither of the two knows is added on the Media page: a ZIP or an ISO with drivers in it,
out of which every Windows gets the right ones. For KVM that is
[virtio-win.iso](https://github.com/virtio-win/virtio-win-pkg-scripts#downloads). For PVSCSI of
VMware it is the [disc of VMware Tools](https://packages.vmware.com/tools/releases/latest/windows/),
and vmxnet3 for an older Windows is in `C:\Program Files\Common Files\VMware\Drivers` on a machine
that has VMware Tools.

Windows takes no hash of a password, as the others do. Netboot sends it hidden the way that Windows
hides one itself. That is not encrypted: whoever gets hold of the answer file can turn it back.

Of anything else, give it the image as “Something else”. What is made like one of these starts
its own installer, which asks its questions at the machine. All the rest starts as if the image
was a disc in a drive. A boot entry of your own can also have a kernel with its initrds, or an
iPXE script. And [`catalogue.yaml`](services/catalogue/catalogue.yaml) says how your own server
gets to know a release that is in no list.

## Settings

Nothing has to be set. What can be is on its pages, under Settings, and is changed while it
runs. Only what it needs before it has its database is read from the environment, or from a file
called `.env` in the folder it is started in. [`.env.example`](.deploy/.env.example) has all of that:

| Variable | When it is not set | |
|---|---|---|
| `ADDR` | `0.0.0.0:8080` | Where the interface and what machines fetch are served |
| `DATA_DIR` | `./data` | The folder of what machines boot from. It can take tens of GB |
| `LOG_FORMAT` | `text` | Or `json`, for something that collects logs |
| `DB_DRIVER` | `sqlite` | Or `postgres`, `mysql`, `mariadb` |
| `DB_NAME` | `netboot.db` | The file, or the name of the database |
| `DB_HOST`, `DB_PORT` | `127.0.0.1`, and the usual port | Where it is, unless it is SQLite |
| `DB_USER`, `DB_PASSWORD` | | Who signs in there |
| `DB_SSLMODE` | `prefer` | For PostgreSQL, whose words these are |
| `AUTH_ENCRYPTION_KEY` | The server makes one | What the [secrets in the database](#how-people-sign-in) are encrypted with |

Images that are put in the folder `iso` in `DATA_DIR` can be chosen on the Media page, so a
large one need not go through a browser. Where Netboot reaches the internet only through a proxy,
`HTTPS_PROXY` and `NO_PROXY` say so, as for other programs.

### Its pages over HTTPS

Under Settings, General. Netboot makes a certificate itself, which browsers ask about once, or takes
one of yours, as PEM. Its pages are at port 443 then. Whoever has opened them there can have all other
browsers sent along. Machines and scripts go on over plain HTTP where they did, because the iPXE for a
BIOS has no HTTPS.

A proxy in front of Netboot can do it as well. There are [examples for HAProxy, nginx, Caddy, Apache
and Traefik](.deploy/README.md#behind-a-proxy), with what to set in Netboot for them. It has to be
told of the proxy under Settings, General. Otherwise everybody seems to be where that is, and shares
the few tries at a password that one address has, and a browser may be told that a page of Netboot
is one of another site.

Machines cannot come that way either. Give them a port for themselves, such as 80: under Settings,
Network boot, open “Where they listen”. They have plain HTTP there, with all that they fetch and none
of the pages, and whoever opens it in a browser can be sent to where those are. When `ADDR` is
`127.0.0.1:8080` then, nobody reaches the pages but through the proxy.

## How machines find it

Under Settings, Network boot. A machine that boots from the network asks its DHCP server
where to go, and there are three ways to have it come here:

| | |
|---|---|
| Beside your DHCP server | That goes on giving out the addresses. Netboot tells machines that ask to boot what to boot |
| Give out addresses too | For a network without a DHCP server. A machine gets its own address, or one from the range of its network |
| Off | How it is at first. Your DHCP server sends machines here |

Beside your DHCP server there is nothing to set on that, unless it says what to boot itself. Machines
go by that before they go by Netboot, so its `next-server` and `filename`, or its options 66 and 67,
have to go. For one machine, `filename "";` in its `host` of ISC's `dhcpd` does it.

The machines have to reach these ports:

| | |
|---|---|
| 8080 TCP | HTTP, for everything after the first program. It is another one if [they have that for themselves](#its-pages-over-https) |
| 69 UDP | TFTP, for the first program |
| 67 UDP | DHCP, unless that is off |
| 4011 UDP | DHCP once more, beside your DHCP server |

A machine with nothing on its disk mostly tries the network by itself. If it does not, pick the
network from the boot menu of its firmware.

With UEFI, a machine starts from its own disk once it is installed, without asking Netboot. To
install it again, start it from the network once, out of that menu.

A BIOS goes by the order in its setup. With the network before the disk, the machine asks at every
start, is sent on to its disk whenever there is nothing to install, and can be installed again with
nobody in front of it. It starts from the disk that comes first there, and from no other. When a
system goes onto another disk, put that one first.

What a machine asked for and was sent while it booted is always in the log, however little else
that is set to have in it. Settings, Logs shows it by itself.

What a machine asks everybody ends at the next router, unless that passes it on, as a
DHCP relay or to a helper address. Give it the address of Netboot, beside that of your
DHCP server if you have one.

### Secure Boot

It can stay on, with nothing to set for it. Machines with UEFI are sent an iPXE that is signed,
Windows is signed as well, and most of Linux comes with a small program, its shim, that vouches
for the kernel. When firmware refuses to start something, the machine says so on its screen and
on its page, and goes on to its own disk.

It has to be off for what is not signed, or has a kernel that no shim starts:

* Alpine and Arch, Debian 10 and 11, Ubuntu 20.04, CentOS Linux 7, CentOS Stream 8, and openSUSE
  Leap 15.6
* on arm64, also AlmaLinux 8, CentOS Stream, and Fedora 43 and 44
* older images, such as those of Red Hat Enterprise Linux 8.0, 9.0 and 10.0: Secure Boot no longer
  takes what they start with. Netboot looks at each image that it gets, and says so on its tile
* on machines with a UEFI of 32 bits, everything

Debian 12 and Ubuntu 22.04 for arm64 are signed, and their GRUB
[crashes on newer firmware](https://bugs.debian.org/1103906) with Secure Boot on. That of the
versions after them does not.

The firmware has to trust the certificate that Microsoft has for everything but Windows, or a
machine never gets further than its bootloader. On some that is a switch, such as “Allow Microsoft
3rd Party UEFI CA”, and off when they are new. Microsoft has
[two such certificates](https://support.microsoft.com/en-us/topic/7ff40d33-95dc-4c3c-8725-a9b95457578e),
from 2011 and from 2023, and not everything is signed with both. AlmaLinux 9 and 10 and Fedora for
arm64 need the newer one, which older firmware only has after an update.

### With your own DHCP server

While it is off here, yours has to tell a machine two things: the address of Netboot, as
the next server or option 66, and the file to boot, as option 67. That is another one for
each kind of firmware, and for iPXE, which is what those files are:

| Who asks | Architecture, option 93 | File |
|---|---|---|
| iPXE, by its user class | | `http://10.20.0.5:8080/boot.ipxe?mac=${netX/mac}` |
| BIOS | 0 | `ipxe/undionly.kpxe` |
| UEFI, x86_64 | 7 and 9 | `ipxe/snponly-shim.efi` |
| UEFI, arm64 | 11 | `ipxe/snponly-arm64-shim.efi` |
| UEFI, i386 | 6 | `ipxe/snponly-i386.efi` |

A shim then loads the file that is called like it without `-shim`. It looks for that where the
header of the DHCP answer has the server and the file, which is what `next-server` and `filename`
fill in, and not where options 66 and 67 do.

For ISC's `dhcpd`, that is this, with the address of your Netboot:

```text
option arch code 93 = unsigned integer 16;

next-server 10.20.0.5;
if exists user-class and option user-class = "iPXE" {
  filename "http://10.20.0.5:8080/boot.ipxe?mac=${netX/mac}";
} elsif option arch = 00:0b {
  filename "ipxe/snponly-arm64-shim.efi";
} elsif option arch = 00:07 or option arch = 00:09 {
  filename "ipxe/snponly-shim.efi";
} elsif option arch = 00:06 {
  filename "ipxe/snponly-i386.efi";
} else {
  filename "ipxe/undionly.kpxe";
}
```

### On a network that leads nowhere

A system that comes from its mirror needs that mirror again when a machine installs it.
Where machines cannot reach one, give Netboot the image of the system on the Media page
instead. Debian, Ubuntu and the Red Hat family then install from this server alone. Leave
the gateway and the name servers of such a network empty, and no installer asks for them.

Of the Red Hat family that takes the DVD: a small image has only the installer in it, and
no packages. openSUSE, Alpine and Arch start from their image too, and then fetch what they
install.

Debian's image goes into the memory of a machine while it is installed, and takes about
twice its size there. So its small one (netinst) is the one to take, for machines with 4 GB
or more. What it installs has no package sources until somebody gives it some.

## How people sign in

With an account that is kept here, which works whatever else is on. Under Settings, Sign-in,
an admin lets in whoever has an account somewhere else already, and says which of their
groups may do what:

| | |
|---|---|
| LDAP or Active Directory | They use their directory password on the ordinary form |
| OpenID Connect | A button sends them to their provider, which has to know the redirect URI that is on the page |
| SAML | A button too. What the provider has to know can be downloaded on the page |

Where the certificate of one of them comes from an authority of your own, the page has a
place for that of the authority.

Passwords and keys that are saved there are encrypted with `auth-encryption.key` in
`DATA_DIR`, or with `AUTH_ENCRYPTION_KEY`, which several servers on one database have to
share. Back it up apart from the database: without it they have to be typed in again.

## The inventory as a file

`netboot export` writes what you have set up as YAML, and `netboot apply` has a server be what a
file says: to keep an inventory in Git beside everything else, for a second server, and for a
bad day. Run them where the server runs, whether it is running or not.

```bash
netboot export --output inventory.yaml     # which only you can read
netboot apply --dry-run inventory.yaml     # says what would change, and changes nothing
netboot apply inventory.yaml
```

For a server that runs as a service that is `sudo netboot export` and `sudo netboot apply`, in
any folder. One in a container does not see your files, so they are piped in and out:

```bash
docker exec netboot /netboot export > inventory.yaml
docker exec --interactive netboot /netboot apply - < inventory.yaml
```

In the file are the networks, snippets, templates, boot entries, groups, machines and install
defaults. The same inventory is always the same file, so what changed is what a comparison
says. Starter files that nobody has changed are left out, because every server has them.

> [!IMPORTANT]
> The passwords in your variables and templates are in it too, so keep it as you keep those. It
> is no backup of the whole server: accounts, settings, leases and history are not in it, nor the
> systems that machines boot. `apply` says which of those are to be fetched.

You can write one yourself, with as little in it as you like. This one is for a server that has
a boot entry called Debian 13:

```yaml
version: 1

networks:
  - name: Lab
    subnet: 10.20.0.0/24
    gateway: 10.20.0.1
    name_servers: [10.20.0.53]

machines:
  - name: web01
    boot_entry: Debian 13
    interfaces:
      - name: eth0
        mac: "52:54:00:12:34:56"
        address: 10.20.0.21
```

All of a file is applied or nothing, and all that is wrong with it is said at once. What a
machine or a network has in the file is all it has: without a `group`, `web01` is in none
afterwards. What is on the server and not in the file stays, unless you add `--prune`, and that
only removes the kinds of thing that the file has. This one says nothing about groups.

**No disk is wiped by applying a file, unless you say that it may be.** A machine that is new
boots from its own disk first, and a file that would have another one install is refused, with
the name of that machine. `--install` allows both. What a machine that is here already boots next
is not in the file, because Netboot changes that itself after each install.

## Backups and newer versions

Some things are not to be had again when they are lost:

| | |
|---|---|
| The database | All that people have set up, and all that happened |
| `auth-encryption.key` in `DATA_DIR` | What the secrets of Sign-in are encrypted with, once there are any. Keep it in another place than the database |
| `drivers` in `DATA_DIR` | The drivers for Windows that you have added |
| `iso` and `catalogue.yaml` in `DATA_DIR` | Whatever you have put there yourself |

The rest of `DATA_DIR` is what machines boot and the newest list of systems. Media can fetch both
again.

PostgreSQL, MySQL and MariaDB have their own ways to make a copy. With SQLite, copy `netboot.db`
while Netboot is stopped: while it runs, the last changes are in another file beside it. This makes
a whole copy at any time:

```bash
sqlite3 netboot.db ".backup 'netboot-copy.db'"
```

A newer version goes in the place of the old one, [with a few commands](.deploy/README.md) or as a
new container on the same volume, and brings the database up to date when it starts. **There is no
way back from that but a copy of the database from before**, so make one first. An older version
does not start on a database that a newer one has changed.

## What it answers

| | |
|---|---|
| `/` | The interface |
| `/api/v1/` | What the interface uses, and scripts can too: [docs/api.md](docs/api.md) has all of it, and so do the pages, under Settings, API docs |
| `/media/` | The files that machines boot, for every address that may boot: a machine that starts cannot sign in |
| `/health` | Whether it is well, for whatever watches over it |
| `/metrics` | What Prometheus can read of it |

### Metrics

Anybody can read them, until an admin has a token made for that under Settings, General. Beside
what every such server says of itself, there is this:

| | |
|---|---|
| `netboot_machines{state}` | How many machines are `installing`, `installed`, `stopped` and so on |
| `netboot_strangers` | How many asked to boot that nobody has added |
| `netboot_installs_total{outcome}` | Installs that `finished`, and those that `stopped` |
| `netboot_service_up{service}` | 1 while `tftp` or `dhcp` runs, or `http` for machines alone, 0 while it is meant to and does not |

An install that gave no sign for two hours is `silent`, and so is a machine that has not asked for
its answer file 15 minutes after its boot script. So this finds a machine that needs somebody:
`netboot_machines{state=~"stopped|silent|cannot_boot"} > 0`.

## Development

It takes Go and Node.js, in the versions [`go.mod`](go.mod) and
[`frontend/.nvmrc`](frontend/.nvmrc) name.

```bash
make build      # build it
make run        # build it and run it
make check      # everything a change has to pass, on SQLite
```

[CONTRIBUTING.md](CONTRIBUTING.md) says how the code is arranged and how a change
gets in.

## License

Apache-2.0. See [LICENSE](LICENSE). A release is also made with the work of others, whose licences
are in its `NOTICE`.

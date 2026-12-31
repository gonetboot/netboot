<div align="center">

<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/gonetboot/netboot/develop/.github/readme-banner-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="https://raw.githubusercontent.com/gonetboot/netboot/develop/.github/readme-banner-light.svg">
    <img alt="Netboot" src="https://raw.githubusercontent.com/gonetboot/netboot/develop/.github/readme-banner.svg" width="356">
  </picture>
</p>

[![GitHub Actions Workflow Status](https://img.shields.io/github/actions/workflow/status/gonetboot/netboot/test.yml?style=for-the-badge&color=22C55E)](https://github.com/gonetboot/netboot/actions/workflows/test.yml)
[![GitHub Release](https://img.shields.io/github/v/release/gonetboot/netboot?style=for-the-badge&color=22C55E)](https://github.com/gonetboot/netboot/releases/latest)
[![Docker Pulls](https://img.shields.io/docker/pulls/gonetboot/netboot?style=for-the-badge&color=1D63ED)](https://hub.docker.com/r/gonetboot/netboot)
[![Docker Image Size](https://img.shields.io/docker/image-size/gonetboot/netboot/latest?style=for-the-badge&color=1D63ED)](https://hub.docker.com/r/gonetboot/netboot)
[![OpenSSF Scorecard](https://img.shields.io/ossf-scorecard/github.com/gonetboot/netboot?style=for-the-badge&label=OpenSSF)](https://scorecard.dev/viewer/?uri=github.com/gonetboot/netboot)
[![License](https://img.shields.io/badge/license-Apache%202-g?style=for-the-badge&color=8B5CF6)](https://github.com/gonetboot/netboot/blob/develop/LICENSE)

Boots and installs Linux and Windows over the network, on bare metal and virtual machines.

</div>

---

> [!WARNING]
> Early development. Nothing is released yet.

Netboot is a single program with its web interface built in. Pick an operating system on a page and
choose which machines get it. The next time they boot from the network, they install themselves.

- **Linux and Windows.** Debian, Ubuntu, the Red Hat family, Fedora, openSUSE, Alpine, Arch, Windows
  and Windows Server. Most of them are fetched for you, with no image to download first.
- **Installs that ask no questions.** Every system comes with an answer file that works as it is,
  and with an editor that knows its format.
- **BIOS and UEFI, PC and Arm.** Most systems install with Secure Boot on.
- **Fits the network you have.** Netboot works beside your DHCP server, can be the DHCP server, or
  lets yours send machines to it.
- **Nothing else to set up.** Its data is in SQLite, or in PostgreSQL, MySQL or MariaDB.
- **Made for teams and scripts.** Roles, sign-in with LDAP, Active Directory, OpenID Connect or
  SAML, an HTTP API, an inventory file for Git, and Prometheus metrics.

[Quick start](#quick-start) · [Supported systems](#supported-systems) ·
[Network boot](#network-boot) · [Configuration](#configuration) ·
[Inventory as a file](#inventory-as-a-file) · [Backups and upgrades](#backups-and-upgrades) ·
[API and monitoring](#api-and-monitoring)

## Quick start

### Docker

```bash
docker run --detach --name netboot --restart unless-stopped --network host \
  --volume netboot:/data gonetboot/netboot
```

Then open port 8080 of the server in a browser.

Netboot needs the host's own network, because a machine without an address broadcasts its request,
and broadcasts do not reach a container that has a network of its own. This works on Linux. On macOS
and Windows, Docker is in a virtual machine, so [run the program itself](#without-docker) there.
Just to look around, `--publish 8080:8080` instead of `--network host` is enough on any system.

The same with Docker Compose:

```yaml
services:
  netboot:
    image: gonetboot/netboot
    restart: unless-stopped
    network_mode: host
    volumes:
      - netboot:/data

volumes:
  netboot:
```

Everything that Netboot stores is in `/data`. To use a folder of the host instead of a volume, give
it to the user that the container runs as: `sudo chown 65532:65532 <folder>`.

The tag `latest` is the newest release. `1`, `1.0` and `1.0.0` stay on that major version, that
minor version or exactly that release. All of them have an image for `linux/amd64` and one for
`linux/arm64`.

### Without Docker

Download the archive for Linux, macOS, FreeBSD or Windows from the
[releases](https://github.com/gonetboot/netboot/releases). The [setup guide][guide] has the commands
that make it a service on each of them. It is in every archive too, in the folder `examples`.

Each release has a `sha256sums.txt` to check downloads with. This confirms that GitHub built a file
from this repository:

```bash
gh attestation verify <file> --repo gonetboot/netboot
```

To just try it, run `./netboot` and open <http://localhost:8080>. Machines ask on ports below 1024,
which on Linux only root can open, unless you allow the file to:

```bash
sudo setcap cap_net_bind_service=+ep netboot
```

### First steps

1. **Create the first account.** It is an admin and can add the others. For safety, this is only
   possible in the first 30 minutes after the server starts. After that, restart it.
2. **Get the bootloaders**, the small files that every machine starts from. The Overview page has a
   button for it.
3. **Get a system** on the Media page, such as Debian.
4. **Add a machine** by its name and MAC address, and choose what it boots.
5. **Have machines boot from Netboot.** Turn on DHCP under Settings, Network boot, or
   [set up your own DHCP server](#your-own-dhcp-server) for it.

Now start the machine from the network. It installs itself, and its page shows how far it is.

> [!CAUTION]
> Installing a system erases the disk of the machine.

## Supported systems

| System | Versions | Architectures |
|---|---|---|
| Debian | 10, 11, 12, 13 | x86_64, aarch64, and i386 for 11 and 12 |
| Ubuntu Server | 20.04, 22.04, 24.04, 26.04 | x86_64, aarch64 |
| Rocky Linux, AlmaLinux | 8, 9, 10 | x86_64, aarch64 |
| CentOS Stream | 8, 9, 10 | x86_64, aarch64 |
| CentOS Linux | 7 | x86_64 |
| Fedora Server | 43, 44, 45 | x86_64, aarch64 |
| openSUSE Leap | 16.0, 16.1 | x86_64, aarch64 |
| Alpine Linux | 3.21, 3.22, 3.23, 3.24, 3.25 | x86_64, aarch64 |
| Arch Linux | Rolling | x86_64 |
| Red Hat Enterprise Linux | 8, 9, 10 | x86_64, aarch64 |
| Windows Server | 2019, 2022, 2025 | x86_64 |
| Windows | 10, 11 | x86_64, and aarch64 for 11 |

**Where they come from.** Choose a system on the Media page. Netboot fetches it from its own mirror
and creates a boot entry with an answer file. Red Hat Enterprise Linux, Windows and Windows Server
need an image from you, because Red Hat and Microsoft do not let others fetch theirs. The Media page
also shows the end of life of each version, which some have already reached.

**What is tested.** [Automated tests][tests] install these systems on virtual machines, with BIOS
and with UEFI, sign in, and compare the result with the answer file. There are two exceptions:
Windows 11 only installs with UEFI, because Microsoft [requires it][windows11], and Windows 10 has
not been through these tests yet.

**Memory.** Most systems install with 4 GB. Ubuntu needs more, because its installer keeps the whole
image in memory: about 12 GB for 24.04 and 10 GB for 26.04. The Media page says so where it is more
than 4 GB.

**Answer files.** A group of machines can have its own answer file for a system, and so can a single
machine. The file of the machine wins over that of its group, and both win over that of the boot
entry.

**New versions** come out more often than Netboot does. “Check for new systems” on the Media page
fetches [the latest list](https://github.com/gonetboot/manifest), and you can install what is new in
it right away. Netboot asks for this list only when somebody presses the button.

### Windows

Windows is installed from Windows PE, which has few drivers for network cards. Netboot adds those of
the Windows that it installs. Add any others on the Media page, as a ZIP or an ISO, and every
Windows gets the ones that fit:

| Hardware | Where the drivers are |
|---|---|
| KVM (virtio) | [virtio-win.iso](https://github.com/virtio-win/virtio-win-pkg-scripts#downloads) |
| VMware PVSCSI | The [disc of VMware Tools](https://packages.vmware.com/tools/releases/latest/windows/) |
| VMware vmxnet3 | Included from Windows Server 2022 on. For an older Windows, take `C:\Program Files\Common Files\VMware\Drivers` from a machine with VMware Tools |

Unlike the Linux installers, Windows takes no hash of a password. Netboot sends it encoded in the
way that Windows uses itself. That is not encryption: anybody who gets the answer file can read the
password.

### Anything else

Upload any other image as “Something else”. If it is built like one of the systems above, its own
installer starts and asks its questions at the machine. Every other image starts as if it were a
disc in the drive. openSUSE Leap 15.6 can be fetched too, but without an answer file, so its
installer asks as well.

A boot entry of your own can have a kernel with its initrds, or an iPXE script. To add a release
that is in no list, describe it in `catalogue.yaml` in the data folder. The first lines of the
[built-in list](https://github.com/gonetboot/netboot/blob/develop/services/catalogue/catalogue.yaml)
explain how.

## Network boot

A machine that boots from the network asks a DHCP server where to go. Under Settings, Network boot,
you choose how it gets to Netboot:

| Setting | What it does |
|---|---|
| Beside your DHCP server | Your DHCP server still gives out the addresses. Netboot only answers machines that ask to boot |
| Give out addresses too | For a network without a DHCP server. A machine gets its own address, or one from the range of its network |
| Off | The default. [Your own DHCP server](#your-own-dhcp-server) sends machines to Netboot |

With “Beside your DHCP server”, your own server needs no changes, unless it already tells machines
what to boot. Machines follow that first, so remove its `next-server` and `filename`, or its options
66 and 67. To do so for one machine in ISC `dhcpd`, put `filename "";` in its `host` block.

Machines need to reach these ports:

| Port | What it is for |
|---|---|
| 8080 TCP | HTTP, for everything after the first bootloader. Machines can also have [a port of their own](#https-and-proxies) |
| 69 UDP | TFTP, for the first bootloader |
| 67 UDP | DHCP, unless it is off |
| 4011 UDP | DHCP too, but only beside your DHCP server |

- **On other networks:** a router does not pass on DHCP requests by itself. Set it up as a DHCP
  relay (helper address) that sends them to Netboot, and to your DHCP server if you have one.
- **With an empty disk**, most machines try the network by themselves. If not, choose it in the boot
  menu.
- **With UEFI**, an installed machine starts from its own disk without asking Netboot. To install it
  again, choose the network in its boot menu once.
- **With a BIOS**, the boot order in its setup decides. If the network comes before the disk, the
  machine asks Netboot at every start, and is sent on to its disk when there is nothing to install.
  So you can install it again without going to it. It starts from the first disk in that order, so
  put the one with the system there.

A machine that boots cannot sign in, so at first everybody who can reach Netboot can fetch what
machines boot. “Who may boot” under Settings, Network boot, limits that to the addresses you enter.

If something goes wrong, look at the page of the machine, and at Settings, Logs. What a machine
asked for and was sent while it booted is always logged, whatever the log level.

### Your own DHCP server

With DHCP off in Netboot, your server has to tell machines two things: the address of Netboot, as
the next server or option 66, and the file to boot, as option 67. The file depends on who asks.
Machines get iPXE first, which then asks again:

| Who asks | Architecture (option 93) | File |
|---|---|---|
| iPXE, by its user class | | `http://10.20.0.5:8080/boot.ipxe?mac=${netX/mac}` |
| BIOS | 0 | `ipxe/undionly.kpxe` |
| UEFI, x86_64 | 7 and 9 | `ipxe/snponly-shim.efi` |
| UEFI, aarch64 | 11 | `ipxe/snponly-arm64-shim.efi` |
| UEFI, i386 | 6 | `ipxe/snponly-i386.efi` |

In ISC `dhcpd`, with `10.20.0.5` as the address of Netboot:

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

Each shim then loads the file of the same name without `-shim`. It looks for the server and the file
in the header of the DHCP answer, which `next-server` and `filename` fill in. It does not read
options 66 and 67.

### Secure Boot

Secure Boot can stay on, with nothing to set up. UEFI machines are sent a signed iPXE, Windows is
signed too, and most Linux systems come with a signed shim that vouches for their kernel. If the
firmware refuses to start something, the machine says so on its screen and on its page, and goes on
to its own disk.

These need Secure Boot to be off:

| Where | What |
|---|---|
| Everywhere | Alpine, Arch, Debian 10 and 11, Ubuntu 20.04, CentOS Linux 7, CentOS Stream 8, openSUSE Leap 15.6 |
| On x86_64 | Also Ubuntu 22.04 |
| On aarch64 | Also AlmaLinux 8, CentOS Stream 9 and 10, Fedora 43 and 44. On newer firmware Debian 12 and Ubuntu 22.04 too, because [their GRUB crashes](https://bugs.debian.org/1103906) |
| With 32-bit UEFI | Everything |
| Older images | Such as Red Hat Enterprise Linux 8.0, 9.0 and 10.0, whose bootloaders Secure Boot no longer accepts. Netboot checks every image and says so on the Media page |

The firmware also has to trust the certificate that Microsoft uses for everything but Windows, or a
machine stops right after its first bootloader. Some machines have a switch for it that is off when
they are new, such as “Allow Microsoft 3rd Party UEFI CA”. There are
[two of these certificates](https://support.microsoft.com/en-us/topic/7ff40d33-95dc-4c3c-8725-a9b95457578e),
from 2011 and 2023. On aarch64, AlmaLinux 9 and 10 and Fedora need the newer one, which older
firmware only has after an update.

### Networks without internet access

A system that came from a mirror needs that mirror again for every install. Where machines cannot
reach it, add the image of the system on the Media page instead. Debian, Ubuntu and the Red Hat
family then install from Netboot alone. Leave the gateway and the name servers of such a network
empty, and no installer asks for them.

- **Red Hat family:** use the DVD. The smaller images have only the installer in them, and no
  packages.
- **Debian:** use the small image (netinst), on machines with at least 4 GB of memory. The installed
  system has no package sources until you add some.
- **openSUSE, Alpine and Arch** start from their image, but still download what they install.

## Configuration

Netboot runs without any configuration. Nearly all settings are on its pages, under Settings, and
can be changed while it runs. Only what it needs before it can open its database comes from the
environment, or from a file called `.env` in the folder that it is started in
([example](https://github.com/gonetboot/netboot/blob/develop/.deploy/.env.example)):

| Variable | Default | What it is |
|---|---|---|
| `ADDR` | `0.0.0.0:8080` | Address and port of the web interface, and of what machines fetch |
| `DATA_DIR` | `./data` | Folder for what machines boot. It can grow to tens of GB |
| `LOG_FORMAT` | `text` | `text`, or `json` for a log collector |
| `DB_DRIVER` | `sqlite` | `sqlite`, `postgres`, `mysql` or `mariadb` |
| `DB_NAME` | `netboot.db` | The file of SQLite, or the name of the database |
| `DB_HOST`, `DB_PORT` | `127.0.0.1`, the usual port | Where the database server is |
| `DB_USER`, `DB_PASSWORD` | | Who signs in there |
| `DB_SSLMODE` | `prefer` | For PostgreSQL: `disable`, `prefer`, `require`, `verify-ca` or `verify-full` |
| `AUTH_ENCRYPTION_KEY` | Created by the server | Encrypts the [secrets in the database](#signing-in) |

The container image sets `DATA_DIR` to `/data` and `LOG_FORMAT` to `json`.

**Databases.** Netboot is tested with every version that is still supported by its makers:
PostgreSQL 15 and newer, MySQL 8.4 and newer, and MariaDB 10.11 and newer. It also runs on a
MariaDB Galera cluster, with all its connections to one of the nodes.

**Large images** need not go through a browser. Put them in the folder `iso` in `DATA_DIR`, and
choose them on the Media page.

**Behind an outgoing proxy**, set `HTTPS_PROXY` and `NO_PROXY`, as for other programs.

### HTTPS and proxies

Turn HTTPS on under Settings, General. Netboot creates a certificate, which every browser warns
about once, or uses yours in PEM format. Its pages are on port 443 from then on, and it can send
browsers there that still come to port 8080. Machines and scripts stay on plain HTTP, because iPXE
has no HTTPS on a BIOS.

A reverse proxy can do HTTPS as well. The setup guide has
[examples for HAProxy, nginx, Caddy, Apache and Traefik][proxies], and says what to set in Netboot
for them:

- **Name the proxy** under Settings, General, “Proxies in front of it”. Otherwise every request
  seems to come from there. Everybody then shares the few attempts at a password that one address
  has, and Netboot may refuse requests from its own pages as those of another site.
- **Give machines a port of their own**, such as 80, because they cannot use the proxy. Under
  Settings, Network boot, open “Where they listen”. That port has plain HTTP with what machines
  fetch and none of the pages, and can send browsers on to them. With `ADDR` set to
  `127.0.0.1:8080`, the pages can only be reached through the proxy.

### Signing in

Netboot has its own accounts, with three roles. Viewers can look at everything, operators also
manage machines and what they boot, and admins manage the settings and the accounts too.

Under Settings, Sign-in, an admin can also let in people who have an account somewhere else, and
choose what each of their groups may do:

| With | How |
|---|---|
| LDAP or Active Directory | People use their directory password on the usual form |
| OpenID Connect | A button leads to the provider, which has to know the redirect URI shown on the page |
| SAML | A button too. What the provider has to know can be downloaded on the page |

If one of these servers has a certificate from an authority of your own, add the certificate of that
authority on the same page.

The passwords and keys saved there are encrypted with `auth-encryption.key` in `DATA_DIR`, or with
`AUTH_ENCRYPTION_KEY`. Servers that share a database need the same key. Back it up separately from
the database. Without it, these passwords and keys have to be entered again.

## Inventory as a file

`netboot export` writes what you have set up as YAML, and `netboot apply` makes a server match such
a file. Use it to keep the inventory in Git, to set up a second server, or to get one back. Run both
on the server, in the folder that Netboot runs in, whether it is running or not:

```bash
netboot export --output inventory.yaml     # only you can read the file
netboot apply --dry-run inventory.yaml     # shows what would change, and changes nothing
netboot apply inventory.yaml
```

If Netboot is a service on Linux, any folder will do, with `sudo`. With Docker, pipe the file in and
out:

```bash
docker exec netboot /netboot export > inventory.yaml
docker exec --interactive netboot /netboot apply - < inventory.yaml
```

No disk is erased because of a file, unless you add `--install`. You can also write a file yourself:
[docs/inventory.md](https://github.com/gonetboot/netboot/blob/develop/docs/inventory.md) has an
example, and says what is in a file and what applying one changes.

> [!IMPORTANT]
> The file contains the passwords from your variables and templates, so keep it as safe as those. It
> is not a backup of the whole server: accounts, settings, leases, history and the systems that
> machines boot are not in it.

## Backups and upgrades

Back up these, because nothing can bring them back:

| What | Why |
|---|---|
| The database | Everything you have set up, and the history |
| `auth-encryption.key` in `DATA_DIR` | The key to the secrets of Sign-in, once there are any. Keep it apart from the database |
| `drivers` in `DATA_DIR` | The Windows drivers you have added |
| `iso` and `catalogue.yaml` in `DATA_DIR` | Whatever you have put there yourself |

The Media page can fetch the rest of `DATA_DIR` again.

PostgreSQL, MySQL and MariaDB have their own tools for backups. With SQLite, this makes a complete
copy at any time:

```bash
sqlite3 netboot.db ".backup 'netboot-copy.db'"
```

Or stop Netboot and copy `netboot.db`. While it runs, the latest changes are in a second file. With
Docker:

```bash
docker stop netboot
docker cp netboot:/data/netboot.db netboot-copy.db
docker start netboot
```

**To upgrade**, replace the program [as the setup guide says][guide]. With Docker, fetch the newer
image, remove the container, and start it again with the command [from above](#docker), on the same
volume:

```bash
docker pull gonetboot/netboot
docker rm --force netboot
```

Netboot updates its database when it starts. **Copy the database first, because that is the only way
back.** An older version does not start on a database that a newer one has changed.

## API and monitoring

| Path | What it is |
|---|---|
| `/api/v1/` | The API that the web interface uses, for scripts too: see [docs/api.md](https://github.com/gonetboot/netboot/blob/develop/docs/api.md), or Settings, API docs |
| `/media/` | The files that machines boot |
| `/health` | Whether Netboot is well. The container image checks it by itself |
| `/metrics` | For Prometheus. Everybody can read them until an admin creates a token for them under Settings, General |

Beside the usual metrics of a server, there are these:

| Metric | What it says |
|---|---|
| `netboot_machines{state}` | How many machines are `installing`, `installed`, `stopped` and so on |
| `netboot_strangers` | How many machines asked to boot that nobody has added |
| `netboot_installs_total{outcome}` | How many installs `finished`, and how many `stopped` |
| `netboot_service_up{service}` | 1 while `tftp`, `dhcp`, `https` or the `http` port for machines runs, and 0 if it is on but does not |

A machine is `silent` when its install has not been heard from for two hours, or when it has not
asked for its answer file 15 minutes after its boot script. This alert finds every machine that
needs attention: `netboot_machines{state=~"stopped|silent|cannot_boot"} > 0`.

## Development

[CONTRIBUTING.md](https://github.com/gonetboot/netboot/blob/develop/CONTRIBUTING.md) explains how to
build Netboot, how the code is arranged and how a change gets in. Report bugs as
[issues](https://github.com/gonetboot/netboot/issues), and security problems
[in private](https://github.com/gonetboot/netboot/blob/develop/SECURITY.md).

## License

Apache-2.0, see [LICENSE](https://github.com/gonetboot/netboot/blob/develop/LICENSE). The licenses
of the software that Netboot is built with are in the file `NOTICE` of every release.

[guide]: https://github.com/gonetboot/netboot/blob/develop/.deploy/README.md
[tests]: https://github.com/gonetboot/netboot/blob/develop/CONTRIBUTING.md#real-machines
[windows11]: https://learn.microsoft.com/en-us/windows/whats-new/windows-11-requirements
[proxies]: https://github.com/gonetboot/netboot/blob/develop/.deploy/README.md#behind-a-proxy

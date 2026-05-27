<div align="center">

# Netboot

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
PostgreSQL, MySQL or MariaDB.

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
macOS, FreeBSD and Windows, each with a unit for systemd. `sha256sums.txt` says
whether it came through whole.

Machines ask on ports that not everybody may listen on. The unit sees to that. On Linux
without it, and not as root, the file has to be allowed to once:

```bash
sudo setcap cap_net_bind_service=+ep netboot
```

Then open <http://localhost:8080>.

## Settings

Nothing has to be set. Most of what can be is on its pages, under Settings, and is
changed while it runs. What it needs before that is read from the environment, or from
a file called `.env` in the folder it is started in. [`.env.example`](.env.example)
has all of it, with what each is for. The few that matter:

| Variable | When it is not set | |
|---|---|---|
| `ADDR` | `0.0.0.0:8080` | Where the interface and what machines fetch are served |
| `DATA_DIR` | `./data` | The folder of what machines boot from. It can take tens of GB |
| `DB_DRIVER` | `sqlite` | Or `postgres`, `mysql`, `mariadb` |
| `DB_NAME` | `netboot.db` | The file, or the name of the database |
| `LOG_FORMAT` | `text` | Or `json`, for something that collects logs |

Images that are put in the folder `iso` in `DATA_DIR` can be chosen on the Media page, so a
large one need not go through a browser. For those that do, a proxy in front of Netboot must
not limit how large they are, and has to pass them on as they come. With nginx that is
`client_max_body_size 0` and `proxy_request_buffering off`.

## How machines find it

Under Settings, Network boot. A machine that boots from the network asks its DHCP server
where to go, and there are three ways to have it come here:

| | | |
|---|---|---|
| Beside your DHCP server | `DHCP_MODE=proxy` | That goes on giving out the addresses, with nothing to set on it. Netboot tells machines that ask to boot what to boot |
| Give out addresses too | `DHCP_MODE=server` | For a network without a DHCP server. A machine gets its own address, or one from the range of its network |
| Off | `DHCP_MODE=off` | How it is at first. Your DHCP server sends machines here |

The machines have to reach these ports:

| | |
|---|---|
| 8080 TCP | HTTP, for everything after the first program |
| 69 UDP | TFTP, for the first program |
| 67 UDP | DHCP, unless that is off |
| 4011 UDP | DHCP once more, beside your DHCP server |

What a machine asks everybody ends at the next router, unless that passes it on, as a
DHCP relay or to a helper address. Give it the address of Netboot, beside that of your
DHCP server if you have one.

### With your own DHCP server

While it is off here, yours has to tell a machine two things: the address of Netboot, as
the next server or option 66, and the file to boot, as option 67. That is another one for
each kind of firmware, and for iPXE, which is what those files are:

| Who asks | Architecture, option 93 | File |
|---|---|---|
| iPXE, by its user class | | `http://10.20.0.5:8080/boot.ipxe?mac=${netX/mac}` |
| BIOS | 0 | `ipxe/undionly.kpxe` |
| UEFI, x86_64 | 7 and 9 | `ipxe/snponly.efi` |
| UEFI, arm64 | 11 | `ipxe/snponly-arm64.efi` |

For ISC's `dhcpd`, that is this, with the address of your Netboot:

```text
option arch code 93 = unsigned integer 16;

next-server 10.20.0.5;
if exists user-class and option user-class = "iPXE" {
  filename "http://10.20.0.5:8080/boot.ipxe?mac=${netX/mac}";
} elsif option arch = 00:0b {
  filename "ipxe/snponly-arm64.efi";
} elsif option arch = 00:07 or option arch = 00:09 {
  filename "ipxe/snponly.efi";
} else {
  filename "ipxe/undionly.kpxe";
}
```

### On a network that leads nowhere

A system that comes from its mirror needs that mirror again when a machine installs it.
Where machines cannot reach one, give Netboot the image of the system on the Media page
instead. Debian, Ubuntu and the Red Hat family then install from this server alone. Leave
the gateway and the name servers of such a network empty, and no installer asks for them.

Debian's image goes into the memory of a machine while it is installed, and takes about
twice its size there, so its small one (netinst) is the one to take. What it installs has
no package sources until somebody gives it some.

## How people sign in

With an account that is kept here, which works whatever else is on. Under Settings, Sign-in,
an admin lets in whoever has an account somewhere else already, and says which of their
groups may do what:

| | | |
|---|---|---|
| LDAP or Active Directory | `DIRECTORY_ENABLED` | They use their directory password on the ordinary form |
| OpenID Connect | `OIDC_ENABLED` | A button sends them to their provider, which has to know the redirect URI that is on the page |
| SAML | `SAML_ENABLED` | A button too. What the provider has to know can be downloaded on the page |

Passwords and keys that are saved there are encrypted with `auth-encryption.key` in
`DATA_DIR`, or with `AUTH_ENCRYPTION_KEY`, which several servers on one database have to
share. Back it up apart from the database: without it they have to be typed in again.

## What it answers

| | |
|---|---|
| `/` | The interface |
| `/api/v1/` | What the interface uses, and scripts can too |
| `/media/` | The files that machines boot, for every address that may boot: a machine that starts cannot sign in |
| `/health` | Whether it is well, for whatever watches over it |
| `/metrics` | What Prometheus can read of it |

### Metrics

Anybody can read them, until an admin has a token made for that under Settings, General, or
`METRICS_TOKEN` is set. Beside what every such server says of itself, there is this:

| | |
|---|---|
| `netboot_machines{state}` | How many machines are `installing`, `installed`, `stopped` and so on |
| `netboot_strangers` | How many asked to boot that nobody has added |
| `netboot_installs_total{outcome}` | Installs that `finished`, and those that `stopped` |
| `netboot_service_up{service}` | 1 while `tftp` or `dhcp` runs, 0 while it is meant to and does not |

An install that gave no sign for two hours is `silent`. So this finds a machine that needs
somebody: `netboot_machines{state=~"stopped|silent|cannot_boot"} > 0`.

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

Apache-2.0. See [LICENSE](LICENSE).

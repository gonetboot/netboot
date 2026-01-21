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

On the host's own network, because the machines that boot have to reach it. For
only a look, `--publish 8080:8080` in its place will do.

### Binary

The [releases](https://github.com/gonetboot/netboot/releases) have one for Linux,
macOS, FreeBSD and Windows, each with a unit for systemd. `sha256sums.txt` says
whether it came through whole.

Then open <http://localhost:8080>.

## Settings

Nothing has to be set. Most of what can be is on its pages, under Settings, and is
changed while it runs. What it needs before that is read from the environment, or from
a file called `.env` in the folder it is started in. [`.env.example`](.env.example)
has all of it, with what each is for. The few that matter:

| Variable | When it is not set | |
|---|---|---|
| `ADDR` | `0.0.0.0:8080` | Where the interface and what machines fetch are served |
| `DB_DRIVER` | `sqlite` | Or `postgres`, `mysql`, `mariadb` |
| `DB_NAME` | `netboot.db` | The file, or the name of the database |
| `LOG_FORMAT` | `text` | Or `json`, for something that collects logs |

## What it answers

| | |
|---|---|
| `/` | The interface |
| `/api/v1/` | What the interface uses, and scripts can too |
| `/health` | Whether it is well, for whatever watches over it |
| `/metrics` | What Prometheus can read of it |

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

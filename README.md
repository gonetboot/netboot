<div align="center">

# Netboot

[![GitHub Actions Workflow Status](https://img.shields.io/github/actions/workflow/status/gonetboot/netboot/test.yml?style=for-the-badge&color=22C55E)](https://github.com/gonetboot/netboot/actions/workflows/test.yml)
[![GitHub Release](https://img.shields.io/github/v/release/gonetboot/netboot?style=for-the-badge&color=22C55E)](https://github.com/gonetboot/netboot/releases/latest)
[![Docker Pulls](https://img.shields.io/docker/pulls/gonetboot/netboot?style=for-the-badge&color=1D63ED)](https://hub.docker.com/r/gonetboot/netboot)
[![Docker Image Size](https://img.shields.io/docker/image-size/gonetboot/netboot/latest?style=for-the-badge&color=1D63ED)](https://hub.docker.com/r/gonetboot/netboot)
[![OpenSSF Scorecard](https://img.shields.io/ossf-scorecard/github.com/gonetboot/netboot?style=for-the-badge&label=OpenSSF)](https://scorecard.dev/viewer/?uri=github.com/gonetboot/netboot)
[![License](https://img.shields.io/badge/license-Apache%202-g?style=for-the-badge&color=8B5CF6)](LICENSE)

Boots and installs Linux and Windows over the network,
on bare metal and virtual machines.

</div>

---

> [!WARNING]
> Early development. Nothing is released yet.

One static binary with the web interface compiled in. It runs on SQLite with
nothing to set up, or on PostgreSQL, MySQL or MariaDB.

## Install

### Docker

```bash
docker run -d --name netboot -p 8080:8080 -v netboot-data:/data gonetboot/netboot:latest
```

### Binary

Download an archive for your platform from the
[releases page](https://github.com/gonetboot/netboot/releases), verify it against `sha256sums.txt`,
and run `./netboot`. Each archive includes a hardened systemd unit and an
annotated `.env.example`.

Then open <http://localhost:8080/health>.

## Configuration

Everything is read from the environment, or from a `.env` file in the working
directory. [`.env.example`](.env.example) lists every variable with its default.

| Variable | Default | Purpose |
|---|---|---|
| `ADDR` | `127.0.0.1:8080` | Listen address |
| `APP_ENV` | `development` | `development` or `production` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `text` | `text` or `json` |
| `DB_DRIVER` | `sqlite` | `sqlite`, `mysql`, `mariadb`, `postgres` |
| `DB_NAME` | `netboot.db` | File path on SQLite, database name elsewhere |
| `METRICS_TOKEN` | *(empty)* | Bearer token required on `/metrics` |

## Endpoints

| Path | Purpose |
|---|---|
| `/` | Web interface |
| `/api/v1/…` | JSON API |
| `/health` | Health check (no credential, never cached) |
| `/metrics` | Prometheus metrics |

## Development

```bash
make build      # build the binary
make run        # run from source
make test       # tests; need nothing installed
make check      # everything CI runs
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the branching model, commit rules
and release process.

## License

Apache-2.0. See [LICENSE](LICENSE).

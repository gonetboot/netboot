# Netboot

network boot and unattended installs for bare metal and virtual machines.

[![Test](https://github.com/gonetboot/netboot/actions/workflows/test.yml/badge.svg?branch=develop)](https://github.com/gonetboot/netboot/actions/workflows/test.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/gonetboot/netboot)](https://hub.docker.com/r/gonetboot/netboot)

One static binary with the web interface compiled in.
It runs on SQLite with no configuration, or on PostgreSQL, MySQL or MariaDB.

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

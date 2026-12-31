# Contributing

Netboot uses GitHub to manage reviews of pull requests.

* If you have a trivial fix or improvement, go ahead and create a pull request,
  addressing (with `@...`) the maintainer of this repository (see
  [MAINTAINERS.md](MAINTAINERS.md)) in the description of the pull request.

* The [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) apply,
  and the conventions below.

* Sign your work to certify that your changes were created by yourself, or you
  have the right to submit it under our license. Read
  https://developercertificate.org/ for all details and append your sign-off to
  every commit message like this:

        Signed-off-by: Random J Developer <example@example.com>

  Commits must also be GPG-signed. `git commit -s -S` does both.

## Branching

`develop` is the default branch and is where pull requests are opened. Nobody
pushes to it directly. `master` only ever receives a merge from `develop` at
release time, and a merge to `master` is what cuts a release, so a pull request
against `master` from any other branch is rejected by CI.

Work happens on `feature/<short-description>` branches taken from `develop`.
That includes fixes and documentation.

## Commit messages

One idea a commit. The subject is a plain sentence in the imperative that says
what the commit does. If the reason is not obvious, a sentence or two below it
say why.

## Building and testing

`make help` lists everything there is. What is used most:

```bash
make build          # the server with its interface, in build/bin/netboot
make check          # everything a change has to pass, on SQLite
make up test-all    # the server's tests on SQLite, PostgreSQL, MySQL and MariaDB, side by side
make test-on DATABASE=mariadb:11.4    # the same on another version of one of them
make up-galera test-galera            # and on a node of a MariaDB Galera cluster
make e2e            # the whole of it, in Chromium, Firefox and WebKit
```

The interface is compiled into the server, so it has to be built first. `make
build` does that. After a bare `go build` the server has the interface that was
built last, or none.

A change to anything in `models/`, `migrations/` or `db/`, and any query, can pass
on one engine and fail on another. `make up` starts the three that are servers, on
ports of their own and only for your machine, and `make down` stops them. The rows of
a cluster are not numbered 1, 2, 3, so nothing may count on that.

To sign in from outside without a provider of your own, run
`go run ./testsupport/providers http://127.0.0.1:8080`, with the address at which your
browser has the server. It is a directory, an OpenID Connect issuer and a SAML
identity provider, and says what to fill in for them under Settings, Sign-in.

### Real machines

`make conformance` has virtual machines boot with real firmware and install real systems
from their real mirrors, and signs in on each of them afterwards. Nothing else can say
that an answer file works, because an installer reads it when it is halfway through. Every
release is installed on a PC with a BIOS, and on the same one again once that is switched to
UEFI, with Secure Boot on if the system can have that. `TestFirmwares` fails until a new one is.

An install takes minutes, so one that has passed is not done again until something of it is
new: what its machine would be sent, the image that it is installed from, or what the test
asks of it. To find that out takes seconds, so run all of them after any change, and only
those are installed that it could touch. What has passed is noted in the cache of your account.
After a month it is due again, because the mirrors have changed by then, and with
`CONFORMANCE_AGAIN=1` it is right away.

```bash
make conformance                        # all that is not known to work
make conformance RUN=TestInstall/debian
make conformance RUN=TestFirmware
make conformance RUN=TestSomethingElse  # what Netboot has no answers for starts, and asks
make conformance RUN='TestMirrors|TestImages'  # only whether what is to be fetched is there
make conformance RUN=TestDatabases      # whether each database that is still looked after is tested
make conformance RUN=TestSignIn         # with OpenLDAP, Active Directory and Keycloak, in a minute
make conformance RUN=TestReaders        # the installers' own tools read whatever the workbench can make
```

It takes QEMU, and Docker for the firmware. Nothing that it starts is on your network. Two
machines run at a time, and give way to all else that your computer has to do.
`SIDE_BY_SIDE=4` has four. What each machine said is kept in the folder that
`CONFORMANCE_KEEP` names.

A machine with another processor than your computer is done in software, which takes about five
times as long, so there are none of those unless you say `CONFORMANCE_EMULATED=1`. On a Mac,
`CONFORMANCE_ARCH=x86_64` beside that tries what a PC gets. The workflow `Installs` has a PC for
each system. It runs once a week, and whenever somebody starts it on the Actions page.

Some systems are installed from an image, and are left out without it. The images are in one
folder, which `CONFORMANCE_IMAGES` names, and are called as their makers call them. With
`CONFORMANCE_FETCH=1` those that anybody may have are fetched into it, up to 11 GB each.
Red Hat's `dvd` is for whoever has an account there, and Windows for whoever agrees to
Microsoft's terms. Call that `Windows-Server-2025-x86_64.iso`, `Windows-11-x86_64.iso` and so
on. Only Windows Server 2025 has SSH in it, and the others get that from Microsoft. The Windows
with virtio needs its drivers as well, which are in
[`virtio-win.iso`](https://github.com/virtio-win/virtio-win-pkg-scripts#downloads).

`make lab-vm` starts one that boots from the server you have running, for you to add and
watch. [`scripts/lab-vm.sh`](scripts/lab-vm.sh) says what can be told it.

## The list of systems

Which systems there are, and where from, is changed in
[gonetboot/manifest](https://github.com/gonetboot/manifest). Every server can have it from there the
same day, whichever Netboot it runs. `services/catalogue/catalogue.yaml` is a copy, for a server
that nobody has told to look for a newer one, and `make catalogue` brings it up to date.

So a list is read by every Netboot that was ever released. `services/catalogue/newer.go` says what
becomes of a word that one does not know. Never give one another meaning than it had in 1.0.0.

## How the server is arranged

Everything it consists of is put together in `app/`, in order, and handed what it
needs. There is no service anywhere that can be had without being handed it.

| Package | |
|---|---|
| `main.go`, `commands.go` | The commands, and what has to happen before there is a server |
| `config/`, `envfile/` | What it is told where it starts, read once |
| `initializers/` | The logger and the database |
| `app/` | The server, put together |
| `api/v1/<resource>/` | One file for each thing that can be asked, which calls a service |
| `api/files/` | What machines fetch, which cannot sign in |
| `services/<subject>/` | The rules and the queries, one package for each subject |
| `models/` | The rows, and no queries |
| `db/` | What differs between the engines, which nothing else knows |
| `migrations/` | The schema, and how a database gets to it |
| `apierr/`, `middlewares/response/` | What can go wrong for a client, and every answer |
| `testsupport/`, `app/apptest/` | A database, and the whole server, for a test |
| `conformance/` | Real machines and real sign-in providers, for the whole server |

* A file for each endpoint, named for what it does: `post_machine.go`,
  `get_machines.go`. `handler.go` has the types, `routes.go` the addresses.
* Who may do what is said once, in `api/v1/routes.go`. `api/routes_test.go` has
  every address the server answers at, so a new one needs a line there. One that a
  script can ask needs another in `docs/api.md`.
* A service returns an `apierr` for what whoever asks can do something about, as a
  whole sentence, because a page shows it as it is. Any other error is wrapped and
  goes to the log.
* What differs between the engines goes in `db/`. Never write a quoted identifier
  in a query, and never name a column with a word that is reserved in one of them.
* What somebody sets up is in the file of `netboot export` too. A test of
  `services/inventoryfile` fails until a new column is in it or on the list of what is
  left out.
* What can be set is on a page and in the database, by `services/settings`. The
  environment only has what the server needs before that, and a test compares it
  with `.deploy/.env.example`.
* Machines on the network of whoever runs a test never hear from it. A test that takes
  a program of its own uses `testsupport/server`, which answers only its own computer.
* Tests use the standard library and the comparisons in `testsupport/check`. New
  code comes with its tests, and the coverage floors only go up: the server's in the
  Makefile, and the interface's in `frontend/vitest.config.ts`.
* Every Go file has the licence header. Comments say why, in full sentences.

[frontend/README.md](frontend/README.md) says the same of the interface.

## Changing the database

A migration that was released is never changed. Add one, as `NNNN_what_it_does.go`, safe
to run twice, with its `Rollback`. The first one makes the tables from the models as they are
now, so a new database has at once what yours adds. It has to look before it adds anything.

What 1.0.0 made on each engine is in `migrations/testdata`, and does not change either. A test
fails for as long as a model has a column or an index that no migration adds there.

## Releasing

1. On a `feature/release-x.y.z` branch, run `make catalogue`, set `VERSION` to
   `x.y.z` and rename `## main / unreleased` in `CHANGELOG.md` to
   `## x.y.z / YYYY-MM-DD` (then add a fresh `## main / unreleased` above it).
   Merge to `develop`.
2. Open a pull request from `develop` to `master` and merge it.
3. If there is no tag `vx.y.z` yet, that makes it. From the tag it builds the
   binaries and the image. Once both are there, the image is published and then
   the GitHub release. Nobody tags by hand.

When the run breaks off once the tag is there, run it again, and it goes on from
the tag. What takes a change to mend takes a new version.

To try one before that, `make dist` builds the same archives into `dist`, for every system,
and `make dist-image` the container image beside them, for `docker load --input`.

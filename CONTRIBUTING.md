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
what the commit does, and the body says why.

## Building

The web interface is compiled into the binary, so it has to be built before the
Go build: `//go:embed` resolves at compile time, and the wrong order produces a
binary that builds cleanly and serves a 404 on its front page. `make build` has
the order right; prefer it over `go build`.

```bash
make build          # the binary, interface first
make run            # run from source
make check          # everything CI runs: fmt, vet, tidy, licence headers, lint, coverage floor
```

## Testing

`make test` runs the suite, which needs nothing installed. It uses SQLite. A
change to anything in `models/`, `migrations/` or `db/` can pass on one engine
and fail on another, so run the full set before opening a pull request:

```bash
make up             # start PostgreSQL, MySQL and MariaDB in containers
make test-all       # run the suite against all four engines
```

## How the code is laid out

Everything the server consists of is constructed in `main.go`, in order, and
passed down. There are no package-level services.

| Package | Owns |
|---|---|
| `config/` | the environment, read once in `main` and validated |
| `initializers/` | the logger and the database handle |
| `db/` | what differs between the database engines, and nothing else does |
| `migrations/` | the schema, applied at startup under a lock and then verified |
| `models/` | the rows; no queries |
| `services/<subject>/` | the rules and the queries, one package a subject |
| `api/v1/<resource>/` | HTTP: one file an endpoint, which calls a service |
| `apierr/`, `middlewares/response/` | the errors a client sees, and every response body |
| `frontend/` | the interface |

* **One file per endpoint**, named for the method and the resource
  (`post_machine.go`, `get_machines.go`). `handler.go` holds the handler with
  its request and response types, `routes.go` the paths.
* **Access control lives on the route group**, set once in `api/v1/routes.go`.
  `api/routes_test.go` asserts the complete route table, so a new route needs a
  line there too.
* Handlers answer with `response.OK`, `Created`, `NoContent`, `Items`,
  `Paginated` or `Fail`. Services return `apierr` values for what the client
  caused, and wrap everything else.
* Anything that differs between engines goes in `db/`. Never write a quoted
  identifier in a query, and never name a column with a word reserved in any of
  the four.
* Every Go file carries the licence header. Comments say why, in full sentences.
* Tests use the standard library only. Anything touching the database uses
  `testsupport.OpenDB(t)`.

## Changing the database schema

Until the first release the whole schema is the baseline migration. After it,
never edit a migration that has shipped: add one in `migrations/` named
`NNNN_short_description.go`, guard it so it is safe to re-run, and write its
`Rollback`. Declare new model columns at the end of the struct.

## Releasing

1. On a `feature/release-x.y.z` branch, set `VERSION` to `x.y.z` and rename
   `## main / unreleased` in `CHANGELOG.md` to `## x.y.z / YYYY-MM-DD` (then add
   a fresh `## main / unreleased` above it). Merge to `develop`.
2. Open a pull request from `develop` to `master` and merge it.
3. CI tags `vx.y.z` on `master`, and the tag builds the binaries, the image and
   the GitHub release. Nobody tags by hand.

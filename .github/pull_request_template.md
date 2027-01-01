<!--
Keep this short — the checklist matters more than the prose. See CONTRIBUTING.md.
Pull requests go feature/<name> -> develop. Only develop is ever merged into master.
-->

## Summary

<!-- What does this change, and why? Link the issue it closes. -->

Closes #

## Type of change

- [ ] Bug fix
- [ ] New feature
- [ ] Breaking change
- [ ] Documentation
- [ ] Build, CI or tooling

## Checklist

- [ ] The title says what this does, as a plain sentence in the imperative
- [ ] Every commit is signed off and GPG-signed (`git commit -s -S`)
- [ ] `make check` passes (fmt, vet, tidy, licence headers, lint, coverage floor)
- [ ] New behaviour has tests; `api/routes_test.go` updated if a route was added
- [ ] **If users will notice this change**, an entry under `## main / unreleased`
      in `CHANGELOG.md` (`[CHANGE]`, `[FEATURE]`, `[ENHANCEMENT]` or `[BUGFIX]`)
- [ ] A new setting is on a page and in the database, not in `.env.example`
- [ ] Frontend: `npm run typecheck` passes; checked in light and dark themes

### If this touches `db/`, `models/` or `migrations/`

- [ ] `make up && make test-all` passes on PostgreSQL, MySQL, MariaDB and SQLite
- [ ] No shipped migration was edited; the new one has a working `Rollback`
- [ ] Engine-specific behaviour lives in `db/`, not in callers

### If this is a release (develop -> master)

- [ ] `VERSION` bumped and `CHANGELOG.md` has `## <VERSION> / <YYYY-MM-DD>`

## Notes for the reviewer

<!-- Trade-offs taken, alternatives rejected, follow-up work. -->

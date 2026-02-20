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
* [FEATURE] Networks with a map of their addresses, which shows who has which and which are free.
* [FEATURE] Boot entries that say what machines can boot: a Linux installer, Windows, an ISO image or an iPXE script, with the answer file and the variables that install it by itself.

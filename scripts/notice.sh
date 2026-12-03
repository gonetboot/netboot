#!/bin/sh
# Prints the file NOTICE of a release: the one that is here, and behind it whose work the release is
# made with, and the terms that it is passed on under. That is Go, the modules that are compiled in
# for the systems that are named, such as linux/amd64, and what the interface has taken from others,
# which its build has written down.
#
# What has no terms with it stops this. So nothing gets into a release that nobody has looked at.
set -eu
cd "$(dirname "$0")/.."

modules() {
  CGO_ENABLED=0 GOOS=${1%/*} GOARCH=${1#*/} go list -deps \
    -f '{{with .Module}}{{if .Version}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' "$2"
}
# The first is what Windows PE fetches files with. The server has it inside on every system.
all=$(modules windows/amd64 ./cmd/netboot-fetch && for target in "$@"; do modules "$target" . || exit 1; done)

cat NOTICE
cat << 'END'

# Licences

Netboot is made with the work of others. This says whose it is, and the terms that it is passed on
under. Netboot itself is under the Apache License 2.0, which is in the file LICENSE.

The source of a Go module is at https://pkg.go.dev/ with its name behind it. The packages of the
interface come after them, and theirs is at https://www.npmjs.com/package/ in the same way.

The container image also has the certificate authorities that Mozilla trusts, from the package
ca-certificates of Alpine Linux, under the Mozilla Public License 2.0. Its text stands below with
github.com/go-sql-driver/mysql, which is under it too.
END

printf '\n## Go - %s\n\n' "$(go env GOVERSION)"
cat "$(go env GOROOT)/LICENSE"

printf '%s\n' "$all" | sort -u | while read -r name version dir; do
  texts=$(find "$dir" -type f \( -iname 'licen[cs]e*' -o -iname 'copying*' -o -iname 'notice*' -o -iname 'patents*' \) \
    ! -name '*.go' ! -name '*.json' | sort)
  [ -n "$texts" ] || { echo "$name has no licence with it" >&2; exit 1; }
  printf '\n## %s - %s\n' "$name" "$version"
  printf '%s\n' "$texts" | while read -r text; do
    printf '\n[%s]\n\n' "${text#"$dir"/}"
    tr -d '\r' < "$text"
    echo
  done
done

echo
sed -n '/^## /,$p' build/spa/licenses.txt

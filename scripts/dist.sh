#!/usr/bin/env bash
# Builds the files of a release into the folder dist: an archive for each system, or for those that
# are named, such as linux/amd64, and their sums. The version is the one in VERSION. `make dist`
# builds what goes into the server first.
#
# release.yml has its files from here as well. So one that somebody tries before there is a release
# is what will be in that.
set -euo pipefail
cd "$(dirname "$0")/.."

version="v$(tr -d '[:space:]' < VERSION)"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

# A tar says whose the files were, and one from a Mac also what no other system can read.
if tar --version | grep -q bsdtar; then
  plain=(--uid 0 --gid 0 --uname root --gname root --no-xattrs --no-mac-metadata)
else
  plain=(--owner root:0 --group root:0)
fi

targets=("$@")
[ $# -gt 0 ] || targets=(
  linux/amd64 linux/arm64 linux/arm
  darwin/amd64 darwin/arm64
  freebsd/amd64
  windows/amd64 windows/arm64
)
scripts/notice.sh "${targets[@]}" > "$stage/NOTICE"

rm -rf dist
mkdir dist
for target in "${targets[@]}"; do
  os=${target%/*} arch=${target#*/}
  name="netboot-$version-$os-$arch"
  binary=netboot
  [ "$os" != windows ] || binary=netboot.exe
  mkdir "$stage/$name"

  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.Version=$version" \
    -o "$stage/$name/$binary" .
  cp LICENSE "$stage/NOTICE" "$stage/$name/"
  # All that setting it up takes. It has another name in here, because one with a dot is easily
  # missed.
  cp -R .deploy "$stage/$name/examples"

  if [ "$os" = windows ]; then
    (cd "$stage" && zip -qrX "$OLDPWD/dist/$name.zip" "$name")
  else
    tar -czf "dist/$name.tar.gz" "${plain[@]}" -C "$stage" "$name"
  fi
  echo "dist/$name"
done
cd dist
sha256sum netboot-* > sha256sums.txt

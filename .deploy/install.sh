#!/bin/sh
# Makes a service of Netboot, on a Linux with systemd, from the folder that a release was
# unpacked into:
#
#   sudo ./install.sh
#
# The one of a newer release puts that in its place. What was set and what is saved stay.
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)

fail() {
  echo "$*" >&2
  exit 1
}

[ "$(id -u)" -eq 0 ] || fail "Only root can install a service: sudo $0"
[ -d /run/systemd/system ] || fail "This computer does not run systemd. $here/netboot runs without it."
for file in netboot netboot.service .env.example; do
  [ -f "$here/$file" ] || fail "There is no $file in $here."
done
# Before anything is replaced by one that is for another processor.
"$here/netboot" --version || fail "That does not run on this computer. Take the release for $(uname -m)."

id netboot > /dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin netboot

install -m 0755 "$here/netboot" /usr/local/bin/netboot
install -m 0644 "$here/netboot.service" /etc/systemd/system/netboot.service
install -d -m 0755 /etc/netboot
if [ ! -f /etc/netboot/netboot.env ]; then
  # It is where a password for a database goes, so nobody else reads it.
  install -m 0640 -g netboot "$here/.env.example" /etc/netboot/netboot.env
fi

systemctl daemon-reload
systemctl enable --quiet netboot
systemctl restart netboot

# With settings that it cannot use it stops at once, and is started again and again.
sleep 2
systemctl is-active --quiet netboot || fail "It does not run. This says why: journalctl --unit netboot"
echo "It is started. Its pages are at port 8080 of this computer, unless /etc/netboot/netboot.env says another."

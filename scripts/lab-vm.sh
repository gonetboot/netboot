#!/bin/sh
# Starts a virtual machine on this computer that boots from a Netboot which runs here, to see
# an install without a machine to spare:
#
#   make lab-vm                                    the usual one
#   make lab-vm NAME=web2 MAC=52:54:00:4e:42:02    another one
#   make lab-vm FRESH=1                            with an empty disk once more
#
# It is on a network of QEMU's own, which hands iPXE the address of the boot script, so nothing
# here answers DHCP on the real one. From there on it does what a real machine does: it asks what
# to boot, installs, says that it is done, and is sent to its own disk the next time. What
# firmware does before that is what `make conformance` tries.
#
#   NAME       which machine. Its disk, and what its firmware remembers, are in data/lab/NAME
#   MAC        its address, by which it is added to Netboot
#   SERVER     where Netboot is on this computer. Unless that is said, at ADDR in .env
#   MEMORY     in megabytes. Debian takes 2560, the Red Hat family 4096 and Ubuntu 10240
#   DISK_SIZE  of a new disk
#   SSH        the port of this computer that leads to its SSH
#
# Its console is this terminal. Ctrl-A and then X turns it off.
set -eu

NAME=${NAME:-lab1}
MAC=${MAC:-52:54:00:4e:42:01}
MEMORY=${MEMORY:-4096}
DISK_SIZE=${DISK_SIZE:-20G}
SSH=${SSH:-2222}

cd "$(dirname "$0")/.."
DIR=data/lab/$NAME

fail() {
  echo "lab-vm: $*" >&2
  exit 1
}

if [ -z "${SERVER:-}" ]; then
  ADDR=$(sed -n 's/^[[:space:]]*ADDR[[:space:]]*=[[:space:]]*//p' .env 2> /dev/null | tr -d "\"'" | tail -n 1)
  SERVER=http://127.0.0.1:${ADDR##*:}
  [ -n "$ADDR" ] || SERVER=http://127.0.0.1:8080
fi

# The processor is the one of this computer, because an install takes hours on any other.
case "$(uname -s) $(uname -m)" in
"Darwin arm64")
  QEMU=qemu-system-aarch64
  LIKE_THIS_ONE="-M virt -accel hvf -cpu host"
  FIRMWARE=$(brew --prefix 2> /dev/null || echo /opt/homebrew)/share/qemu
  CODE=$FIRMWARE/edk2-aarch64-code.fd
  STORE=$FIRMWARE/edk2-aarch64-vars.fd
  [ -f "$STORE" ] || STORE=$FIRMWARE/edk2-arm-vars.fd # as QEMU called it before 11.2
  LOADER=ipxe-arm64.efi
  ARCH=aarch64
  ;;
"Linux x86_64")
  QEMU=qemu-system-x86_64
  LIKE_THIS_ONE="-M q35 -accel kvm -cpu host"
  CODE=/usr/share/OVMF/OVMF_CODE_4M.fd
  STORE=/usr/share/OVMF/OVMF_VARS_4M.fd
  LOADER=ipxe.efi
  ARCH=x86_64
  ;;
"Linux aarch64")
  QEMU=qemu-system-aarch64
  LIKE_THIS_ONE="-M virt -accel kvm -cpu host"
  CODE=/usr/share/AAVMF/AAVMF_CODE.fd
  STORE=/usr/share/AAVMF/AAVMF_VARS.fd
  LOADER=ipxe-arm64.efi
  ARCH=aarch64
  ;;
*) fail "there is no way to do this on $(uname -s) with $(uname -m) yet" ;;
esac
command -v "$QEMU" > /dev/null || fail "$QEMU is not installed"
[ -f "$CODE" ] || fail "there is no firmware for it: $CODE is missing"

curl --silent --fail --max-time 3 --output /dev/null "$SERVER/health" ||
  fail "nothing answers at $SERVER. Start Netboot first"
mkdir -p "$DIR"
curl --silent --fail --max-time 60 --output "$DIR/$LOADER" "$SERVER/media/ipxe/$LOADER" ||
  fail "Netboot has no bootloaders yet. The Media page gets them"
if [ -n "${FRESH:-}" ] || [ ! -f "$DIR/disk" ]; then
  qemu-img create -q -f qcow2 "$DIR/disk" "$DISK_SIZE"
  cp "$STORE" "$DIR/firmware"
fi

cat << EOF

  $NAME is $ARCH, and its address is $MAC.

  Add it to Netboot at $SERVER with that, and choose a system for $ARCH.
  Until then it is listed there among those that asked to boot.

  When it is installed:  ssh -p $SSH root@127.0.0.1
  To turn it off:        Ctrl-A, then X

EOF

# Its disk is on SCSI, and so has the name that most machines have it by. The iPXE that QEMU
# puts on a network card is left out for the one that Netboot has.
# shellcheck disable=SC2086 # they are several words
exec "$QEMU" $LIKE_THIS_ONE -smp 2 -m "$MEMORY" -display none -serial mon:stdio \
  -drive "if=pflash,format=raw,readonly=on,file=$CODE" \
  -drive "if=pflash,format=raw,file=$DIR/firmware" \
  -device virtio-scsi-pci -device scsi-hd,drive=disk \
  -drive "if=none,id=disk,format=qcow2,file=$DIR/disk" \
  -netdev "user,id=net0,hostfwd=tcp:127.0.0.1:$SSH-:22,bootfile=http://10.0.2.2:${SERVER##*:}/boot.ipxe" \
  -device "virtio-net-pci,netdev=net0,mac=$MAC,romfile=" \
  -kernel "$DIR/$LOADER"

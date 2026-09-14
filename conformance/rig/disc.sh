#!/bin/bash
# Makes /out/disc-x86_64.iso, the image of a disc that a PC starts by its BIOS and by UEFI. There is
# nothing in it that Netboot knows anything of.
set -eu
. /rig/starts.sh

mkdir /tmp/disc
for_bios /tmp/disc/bios.img "This is the disc."
for_uefi /tmp/disc/uefi.img "This is the disc."
xorriso -as mkisofs -quiet -V SOMETHING -o /out/disc-x86_64.iso \
  -b bios.img -no-emul-boot -boot-load-size 4 -eltorito-alt-boot -e uefi.img -no-emul-boot /tmp/disc

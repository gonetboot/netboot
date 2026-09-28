#!/bin/bash
# Makes /out/disc-x86_64.iso, the image of a disc that a PC starts by its BIOS and by UEFI. There is
# nothing in it that Netboot knows anything of. And beside it changed-x86_64.iso, which is the same
# but for one letter in what UEFI starts, so that nobody has signed that.
set -eu
. /rig/starts.sh

mkdir /tmp/disc
for_bios /tmp/disc/bios.img "This is the disc."
for_uefi /tmp/disc/uefi.img "This is the disc."
image() {
  xorriso -as mkisofs -quiet -V SOMETHING -o "/out/$1" \
    -b bios.img -no-emul-boot -boot-load-size 4 -eltorito-alt-boot -e uefi.img -no-emul-boot /tmp/disc
}
image disc-x86_64.iso
sed 's/This program cannot be run/This program cannot be ran/' /given/data/media/ipxe/snponly-shim.efi > /tmp/changed.efi
mcopy -o -i /tmp/disc/uefi.img /tmp/changed.efi ::/EFI/BOOT/BOOTX64.EFI
image changed-x86_64.iso

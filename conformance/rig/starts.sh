# shellcheck shell=bash
# What a machine finds on a disk of its own, or on a disc. All that it does when it is started is
# to say so on the serial port, so that a test can see that it was.

# for_bios <file> <text>: a sector that a BIOS starts. The program in it sends the text that is
# after it, a letter at a time, and stops:
#
#          cld; xor ax,ax; mov ds,ax; mov si,text; mov dx,3f8h
#   next:  lodsb; test al,al; jz stop; out dx,al; jmp next
#   stop:  hlt; jmp stop
for_bios() {
  printf '\xfc\x31\xc0\x8e\xd8\xbe\x16\x7c\xba\xf8\x03\xac\x84\xc0\x74\x03\xee\xeb\xf8\xf4\xeb\xfd%s\r\n\0' "$2" > "$1"
  truncate -s 510 "$1"
  printf '\x55\xaa' >> "$1"
}

# for_uefi <file> <text>: a disk with a program that UEFI starts, whether Secure Boot is on or not.
# That is what a machine loads from the network too, out of the folder of the server, and does what
# the script beside it says. By this name, the shim goes on to an ipxe.efi.
for_uefi() {
  printf '#!ipxe\necho %s\nsleep 600\n' "$2" > /tmp/autoexec.ipxe
  mformat -C -T 8192 -i "$1" ::
  mmd -i "$1" ::/EFI ::/EFI/BOOT
  mcopy -i "$1" /given/data/media/ipxe/snponly-shim.efi ::/EFI/BOOT/BOOTX64.EFI
  mcopy -i "$1" /given/data/media/ipxe/snponly.efi ::/EFI/BOOT/ipxe.efi
  mcopy -i "$1" /tmp/autoexec.ipxe ::/EFI/BOOT/autoexec.ipxe
}

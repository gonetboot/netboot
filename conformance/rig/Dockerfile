# Where a machine starts on a network of its own: real firmware, another DHCP server, and what it
# takes to put them on one switch. See rig.sh.
#
# It is Debian 12 because of its firmware for virtual machines. That can start from the network.
# The ones in Debian 13 and in QEMU itself know the card and offer nothing to start from it, unless
# they find a source of chance.
#
# For Arm that of Debian 13 is here as well, which install_test.go has for Secure Boot: the one of
# Debian 12 does not run on the processors of Apple. It gets a list of its own of what it trusts,
# because Debian's has only the first of the two certificates that Microsoft signs with, and some
# systems for Arm are signed with the second.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979 AS arm

RUN apt-get update \
 && apt-get install -y --no-install-recommends qemu-efi-aarch64 python3-virt-firmware \
 && virt-fw-vars --input /usr/share/AAVMF/AAVMF_VARS.fd --output /AAVMF_VARS.secure.fd --enroll-generate netboot --secure-boot

FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      qemu-system-x86 ovmf ovmf-ia32 seabios ipxe-qemu \
      dnsmasq-base iproute2 tcpdump curl procps ca-certificates mtools xorriso \
 && rm -rf /var/lib/apt/lists/*

COPY --from=arm /usr/share/AAVMF/AAVMF_CODE.secboot.fd /AAVMF_VARS.secure.fd /usr/share/AAVMF/

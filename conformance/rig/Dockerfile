# Where a machine starts on a network of its own: real firmware, another DHCP server, and what it
# takes to put them on one switch. See rig.sh.
#
# It is Debian 12 because of its firmware for virtual machines. That can start from the network.
# The ones in Debian 13 and in QEMU itself know the card and offer nothing to start from it.
FROM debian:bookworm-slim@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      qemu-system-x86 ovmf ovmf-ia32 seabios ipxe-qemu \
      dnsmasq-base iproute2 tcpdump curl procps ca-certificates mtools xorriso \
 && rm -rf /var/lib/apt/lists/*

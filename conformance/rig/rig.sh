#!/bin/bash
# Starts one machine on a network that nobody else is on, and keeps what came of it. It runs in a
# container without any network, see firmware_test.go, so nothing that answers DHCP here is ever
# heard by another machine.
#
#   lan ─┬─ machine   QEMU, with real firmware
#        ├─ netboot   Netboot, at .2
#        └─ other     the DHCP server that was there first, at .1, which knows nothing of booting
#
# Behind a router the machine is on a network of its own. The router passes DHCP on to the
# servers on the other one, as "ip helper-address" has it do:
#
#   far ─┬─ machine
#        └─ router    at .1, and on lan at .254
#
# What to do is in the environment:
#
#   NET       the first three numbers of the network that the machine is on
#   MAC       the address of its card
#   FIRMWARE  uefi, open, uefi32 or bios, which know nothing and load a bootloader over TFTP, or
#             ipxe, which is a BIOS too, but the network card has iPXE on it. Of these it is uefi
#             that has Secure Boot on.
#   MODE      what Netboot does about DHCP: proxy or server
#   OTHER     yes when there is the other DHCP server
#   ROUTER    yes when the machine is behind one
#   UNTIL     what has to appear on the console of the machine or in the log of the server
#   WITHIN    in how many seconds
#
# The server is /netboot, and /given what it has on its disk. /card is card/main.go. What was seen
# goes to /out.
set -eu
trap 'chmod -R a+rwX /out' EXIT # for whoever runs the test, who is not root on Linux
. /rig/starts.sh

LAN=$NET
ON=lan
if [ "$ROUTER" = yes ]; then
  LAN=10.99.0
  ON=far
fi

# network <name>: a switch.
network() {
  ip link add "$1" type bridge
  ip link set "$1" up
}

# join <who> <network> <address>: plugs somebody in, who is made when they are not there yet.
join() {
  ip netns add "$1" 2> /dev/null || true
  ip link add "$1-$2" type veth peer name "$2-$1"
  ip link set "$2-$1" master "$2" up
  ip link set "$1-$2" netns "$1"
  ip -n "$1" address add "$3/24" dev "$1-$2"
  ip -n "$1" link set "$1-$2" up
  ip -n "$1" link set lo up
}

network lan
join netboot lan "$LAN.2"
join other lan "$LAN.1"
RELAYED=(--dhcp-relay="$NET.1,$LAN.2")
if [ "$ROUTER" = yes ]; then
  network far
  join router lan "$LAN.254"
  join router far "$NET.1"
  ip netns exec router sysctl -qw net.ipv4.ip_forward=1
  ip -n netboot route add default via "$LAN.254"
  ip -n other route add default via "$LAN.254"
  [ "$OTHER" = yes ] && RELAYED+=(--dhcp-relay="$NET.1,$LAN.1")
  ip netns exec router dnsmasq --port=0 --no-resolv --user=root --pid-file= --log-dhcp --log-facility=/out/router.txt "${RELAYED[@]}"
fi
ip tuntap add machine mode tap
ip link set machine master "$ON" up

if [ "$OTHER" = yes ]; then
  ip netns exec other dnsmasq --port=0 --no-resolv --user=root --pid-file= --log-dhcp --log-facility=/out/other.txt \
    --dhcp-range="$NET.100,$NET.200,255.255.255.0,1h" --dhcp-option="3,$NET.1" --dhcp-option="6,$NET.1" --dhcp-leasefile=/tmp/leases
fi

# On Ubuntu AppArmor lets it have files of this name alone, in a container as well.
tcpdump -i "$ON" -n -U -w /tmp/packets.pcap 'port 67 or port 68 or port 69 or port 4011' 2> /dev/null &
TCPDUMP=$!

cp -r /given /tmp/netboot
cd /tmp/netboot
ip netns exec netboot env ADDR=0.0.0.0:8080 DATA_DIR=/tmp/netboot/data DB_NAME=/tmp/netboot/netboot.db \
  /netboot > /out/server.txt 2>&1 &
for _ in $(seq 100); do
  ip netns exec netboot curl -fs http://127.0.0.1:8080/health > /dev/null && break
  sleep 0.2
done
NETBOOT=$(pidof netboot)

# set_up <method> <path> <what>: has it do something, as the admin that it was given with.
set_up() {
  ip netns exec netboot curl -fsS -o /dev/null -b /tmp/cookies -c /tmp/cookies -X "$1" -d "$3" "http://127.0.0.1:8080/api/v1$2"
}
set_up POST /auth/sign-in '{"username":"conformance","password":"correct horse battery"}'
set_up PATCH /settings/network-boot "{\"dhcp_mode\":\"$MODE\"}"

ACCELERATED=tcg
[ -e /dev/kvm ] && [ "$(uname -m)" = x86_64 ] && ACCELERATED=kvm
case "$FIRMWARE" in
  uefi* | open)
    # What does Secure Boot has to be able to lock its flash, and cannot sleep. Of 32 bits there is
    # only one that could, and it is off there.
    MACHINE=(-machine q35,smm=on -global driver=cfi.pflash01,property=secure,value=on -global ICH9-LPC.disable_s3=1)
    case "$FIRMWARE" in
      uefi) CODE=OVMF_CODE_4M.secboot.fd STORE=OVMF_VARS_4M.ms.fd ;;
      uefi32) CODE=OVMF32_CODE_4M.secboot.fd STORE=OVMF32_VARS_4M.fd ;;
      open) CODE=OVMF_CODE_4M.fd STORE=OVMF_VARS_4M.fd MACHINE=(-machine q35) ;;
    esac
    cp "/usr/share/OVMF/$STORE" /tmp/store
    for_uefi /tmp/disk "This is its own disk."
    # Without the iPXE that QEMU puts on the card, it is the firmware that asks the network.
    MACHINE+=(-device "virtio-net-pci,netdev=net0,mac=$MAC,bootindex=1,romfile="
      -drive "if=pflash,format=raw,readonly=on,file=/usr/share/OVMF/$CODE" -drive if=pflash,format=raw,file=/tmp/store)
    ;;
  bios)
    # What the machine sends goes through the last of the filters first.
    /card /tmp/says /tmp/passes &
    for_bios /tmp/disk "This is its own disk."
    MACHINE=(-machine pc,graphics=off -device "e1000,netdev=net0,mac=$MAC,bootindex=1"
      -chardev socket,id=says,path=/tmp/says,server=on,wait=on -chardev socket,id=passes,path=/tmp/passes,server=on,wait=on
      -object filter-redirector,id=in,netdev=net0,queue=rx,indev=passes -object filter-redirector,id=out,netdev=net0,queue=rx,outdev=says)
    ;;
  ipxe)
    for_bios /tmp/disk "This is its own disk."
    MACHINE=(-machine pc,graphics=off -device "virtio-net-pci,netdev=net0,mac=$MAC,bootindex=1")
    ;;
esac
touch /out/console.txt
qemu-system-x86_64 -accel "$ACCELERATED" -m 1024 -display none -no-reboot -serial file:/out/console.txt \
  -netdev tap,id=net0,ifname=machine,script=no,downscript=no "${MACHINE[@]}" \
  -drive if=none,id=own,format=raw,file=/tmp/disk -device ide-hd,drive=own,bootindex=2 > /out/qemu.txt 2>&1 &
QEMU=$!

for _ in $(seq "$WITHIN"); do
  grep -aqE "$UNTIL" /out/console.txt /out/server.txt && break
  kill -0 $QEMU 2> /dev/null || break
  sleep 1
done
sleep 3 # for what the machine is about to say of it, and for the server to write it down

# What the server knows by now is read from its folder, which it leaves whole when it is stopped.
kill $QEMU $TCPDUMP 2> /dev/null || true
kill "$NETBOOT"
while kill -0 "$NETBOOT" 2> /dev/null; do sleep 0.1; done
cp netboot.db /out/
tcpdump -r /tmp/packets.pcap -n -v | cat > /out/packets.txt

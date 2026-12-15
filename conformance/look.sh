# What an installed system says of itself, for story_test.go: a line for each thing, with what it
# is about in front. It has to work in the shell of every system, and with the tools that each
# comes with.
say() { printf "%s: %s\n" "$1" "$2"; }

# Somebody can sign in while it still starts, and some of it is only set up then: cloud-init does
# that with the time zone. Something can also wait for a network that never comes.
systemctl is-system-running --wait > /dev/null 2>&1

say id "$(cat /etc/machine-id 2>/dev/null || cat /etc/ssh/ssh_host_ed25519_key.pub)"
say name "$(cat /proc/sys/kernel/hostname)"
say system "$(. /etc/os-release && echo "$PRETTY_NAME")"
say firmware "$([ -d /sys/firmware/efi ] && echo UEFI || echo BIOS)"
# There are four bytes of something else before the one that says so.
say "secure boot" "$([ "$(od -An -tu1 -j4 -N1 /sys/firmware/efi/efivars/SecureBoot-* 2>/dev/null | tr -d ' ')" = 1 ] && echo on || echo off)"
say root "$(df -P / | tail -n 1 | cut -d' ' -f1)"
# Not every system comes with an lsblk that knows this.
lsblk -rno PARTTYPENAME 2>/dev/null | sed -n 's/\\x20/ /g; /./p' | while read -r kind; do say "has a partition" "$kind"; done
say kernel "$(cat /proc/cmdline)"
say zone "$(readlink /etc/localtime || date +%Z)"

# What there is over IPv6 a router says by itself, which can take some seconds longer.
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
  if ip -6 route show default 2>/dev/null | grep -q ^default; then break; fi
  sleep 1
done
ip -o addr show | while read -r _ card _ address rest; do
  case $rest in *dynamic*) for=lent ;; *) for=fixed ;; esac
  say address "$card $address $for"
done
ip -o link show | while read -r line; do say mtu "$line"; done

# Where ip is the one of busybox, it shows all the others as well.
for version in "" -6; do
  ip $version route show default | while read -r to way; do
    [ "$to" = default ] || continue
    case $way in *via*) way=${way#*via } ;; *) way=${way#*dev } ;; esac
    say "way out$version" "${way%% *}"
  done
done
# Nobody is at either of these addresses. What is asked is which way it would answer them.
ip -o addr show scope global | while read -r _ _ family address _; do
  address=${address%/*}
  case $family in
    inet) far=192.0.2.1 near=${address%.*}.99 version= ;;
    *) far=2001:db8::1 near=${address%%::*}::99 version=-6 ;;
  esac
  say "way far" "$address $(ip $version route get "$far" from "$address" | head -n 1)"
  say "way next door" "$address $(ip $version route get "$near" from "$address" | head -n 1)"
done
systemctl --failed --plain --no-legend 2>/dev/null | while read -r unit _; do say "did not start" "$unit"; done

# What stands for all of them where systemd looks names up is none that it was told of.
grep -hs ^nameserver /etc/resolv.conf /run/systemd/resolve/resolv.conf | grep -v 127.0.0.53 | while read -r _ server; do say "name server" "$server"; done

# A time server that is only written down is of no use. Something has to read that at every start.
for service in chronyd chrony systemd-timesyncd; do
  [ "$(systemctl is-enabled $service 2>/dev/null)" = enabled ] && say "keeps the time" "$service"
done
rc-update show default 2>/dev/null | grep -q chronyd && say "keeps the time" chronyd
say "time server" "$(grep -rhs netboot.invalid /etc/chrony.conf /etc/chrony/chrony.conf /etc/chrony.d /etc/systemd/timesyncd.conf.d | tr '\n' ' ')"
say domain "$(grep -rhs netboot.invalid /etc/resolv.conf /etc/hosts /etc/hostname /etc/NetworkManager/system-connections /etc/netplan \
  /etc/systemd/network /etc/network/interfaces /run/systemd/resolve/resolv.conf | tr '\n' ' ')"
while read -r key; do say key "$key"; done < /root/.ssh/authorized_keys

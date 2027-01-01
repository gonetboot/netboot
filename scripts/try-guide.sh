#!/usr/bin/env bash
# Follows the guide to setting Netboot up, .deploy/README.md, on a computer of the system that it is
# for: with its own commands, word for word, and with the folder that comes out of a release.
#
#   scripts/try-guide.sh Linux netboot-v1.0.0-linux-amd64
#
# In between it looks whether all is as the guide says. The computer has to be there for nothing
# else, as those of GitHub are: what Netboot has kept stays on it, and the account that it ran as.
#
# FreeBSD is in a virtual machine, which takes commands over SSH, and has its port 8080 on this
# computer, and its port 80 at 8081. SSH is what gets there: "ssh -p 2222 root@127.0.0.1".
set -euo pipefail
system=$1
cd "$2"
site=http://127.0.0.1:8080
machines=http://127.0.0.1
[ "$system" != FreeBSD ] || machines=http://127.0.0.1:8081
who='{"username": "alice", "password": "correct horse battery"}'

# block is what stands at one place in the chapter of this system: the first commands, the second…
block() {
  awk -v chapter="## $system" -v want="$1" '
    /^## / { here = $0 == chapter; next }
    here && /^```[a-z]+$/ { on = ++n == want; next }
    /^```$/ { on = 0 }
    on
  ' examples/README.md
}

# there does something on the computer that Netboot runs on, and stops where that goes wrong.
there() {
  case $system in
    Windows)
      { echo '$ErrorActionPreference = "Stop"'; cat; echo 'if ($LASTEXITCODE) { exit $LASTEXITCODE }'; } > there.ps1
      powershell -NoProfile -ExecutionPolicy Bypass -File there.ps1
      ;;
    FreeBSD) { echo 'cd /root/netboot'; cat; } | $SSH sh -ex ;;
    *) cat > there.sh && bash -ex there.sh ;;
  esac
}

follow() {
  for n in "$@"; do
    echo "== $system, commands $n"
    # The image to try is the one that is here. What there is to pull is the last release.
    commands=$(block "$n" | sed 's/^docker pull /: &/')
    [ -n "$commands" ] || { echo "the guide has none there"; exit 1; }
    there <<< "$commands"
  done
}

ask() { curl --silent --show-error --fail --max-time 10 --header 'Content-Type: application/json' "$@"; }

number() {
  if [ "$system" = Windows ]; then there <<< '(Get-Process netboot).Id'; else there <<< 'pgrep -x netboot'; fi 2> /dev/null | tr -d '\r' || true
}

# runs waits for a Netboot that is not the one from before, with its pages, and that answers the
# first thing that a machine asks. Windows looks once a minute whether it has to start it.
runs() {
  for _ in $(seq 100); do
    now=$(number)
    if [ -n "$now" ] && [ "$now" != "$last" ] \
      && ask "$site/health" 2> /dev/null | grep '"interface":true' \
      && ask "$site/metrics" | grep -x 'netboot_service_up{service="tftp"} 1'; then
      last=$now
      return
    fi
    sleep 1
  done
  echo "Netboot does not run: ${now:-no process}"
  case $system in
    Linux) sudo journalctl --unit netboot --no-pager --lines 40 ;;
    macOS) sudo launchctl print system/io.github.gonetboot.netboot; sudo tail -40 /usr/local/var/netboot/netboot.log ;;
    FreeBSD) there <<< 'tail -40 /var/log/messages' ;;
    Windows) there <<< 'Get-ScheduledTask Netboot | Get-ScheduledTaskInfo' ;;
    Docker) docker logs netboot ;;
  esac
  exit 1
}

last=
case $system in
  Linux) follow 1 2; newer=(4) remove=5 as=netboot ;;
  macOS) follow 1 2; newer=(3) remove=4 as=daemon ;;
  FreeBSD) follow 1 2 3; newer=(4) remove=5 as=netboot ;;
  Windows) follow 1; newer=(3) remove=4 as='LOCAL SERVICE' ;;
  Docker) follow 1; newer=(2 1) remove='' as=65532 ;;
esac
runs
ask --cookie-jar jar --data "$who" "$site/api/v1/auth/setup" > /dev/null

echo "== machines can have port 80, as they do behind a proxy"
ask --cookie jar --header "Origin: $site" --request PATCH --data '{"http_addr": ":80"}' "$site/api/v1/settings/network-boot" | grep -o '"http":{[^}]*}'
ask --user-agent iPXE/2.0 "$machines/boot.ipxe" | grep '^#!ipxe'

echo "== it may do as little as the guide says"
case $system in
  Windows) there <<< '(Get-Process netboot -IncludeUserName).UserName' ;;
  *) there <<< "ps -o user= -p $last" ;;
esac | tee as.txt
grep -q "$as" as.txt

echo "== it is there again when it has died"
case $system in
  Windows) there <<< 'Stop-Process -Name netboot -Force' ;;
  FreeBSD) there <<< "kill -9 $last" ;;
  *) there <<< "sudo kill -9 $last" ;;
esac
runs

echo "== a newer version, which still knows who may sign in"
follow "${newer[@]}"
runs
ask --data "$who" "$site/api/v1/auth/sign-in" > /dev/null

[ -n "$remove" ] || exit 0
echo "== and nothing of it is left once it is removed, but for what it kept"
follow "$remove"
sleep 2
if [ -n "$(number)" ] || ask "$site/health" 2> /dev/null; then
  echo "it still runs"
  exit 1
fi
case $system in
  Linux) there <<< 'sudo test -e /var/lib/netboot/netboot.db; ! test -e /usr/local/bin/netboot' ;;
  macOS) there <<< 'sudo test -e /usr/local/var/netboot/netboot.db; ! test -e /usr/local/bin/netboot' ;;
  FreeBSD) there <<< 'test -e /var/db/netboot/netboot.db; ! test -e /usr/local/bin/netboot' ;;
  Windows) there <<< 'if ((Test-Path "$env:ProgramFiles\Netboot") -or -not (Test-Path "$env:ProgramData\Netboot\netboot.db")) { throw "that is not so" }' ;;
esac

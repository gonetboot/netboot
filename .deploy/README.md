# Setting up Netboot

Netboot is one program and needs nothing else. This is how to have it start with the computer it is
on:

[Linux](#linux) · [macOS](#macos) · [FreeBSD](#freebsd) · [Windows](#windows) · [Docker](#docker) ·
[Behind a proxy](#behind-a-proxy)

For all but Docker, get the file for your system from the
[releases](https://github.com/gonetboot/netboot/releases) and unpack it. Open a terminal in the
folder that comes out of it. Every command here starts from there.

Once Netboot runs, open `http://` with the address of the computer and `:8080` behind it, and make
the first account.

## Where everything is

| | Program | Settings | What it keeps |
|---|---|---|---|
| Linux | `/usr/local/bin/netboot` | `/etc/netboot/netboot.env` | `/var/lib/netboot` |
| macOS | `/usr/local/bin/netboot` | `/usr/local/var/netboot/.env` | `/usr/local/var/netboot` |
| FreeBSD | `/usr/local/bin/netboot` | `/var/db/netboot/.env` | `/var/db/netboot` |
| Windows | `C:\Program Files\Netboot\netboot.exe` | `C:\ProgramData\Netboot\.env` | `C:\ProgramData\Netboot` |

Nothing in the settings has to be changed. They say where the database is when it is not a file that
Netboot makes, and where to keep the systems that machines install, which can take tens of GB.
Restart Netboot after you change them. All the rest is set on its pages.

If a firewall is on, it has to let these ports through:

| | |
|---|---|
| 8080 TCP | The pages, and what machines fetch |
| 69 UDP | TFTP, for the first program that a machine gets |
| 67 and 4011 UDP | DHCP, once you turn that on under Settings, Network boot |

Before you put a newer version in place, [make a copy of the database](https://github.com/gonetboot/netboot#backups-and-newer-versions).

## Linux

This is for a Linux with systemd, which nearly all of them have:

```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin netboot
sudo install -d /etc/netboot
sudo test -e /etc/netboot/netboot.env || sudo install -m 0640 -g netboot examples/.env.example /etc/netboot/netboot.env
sudo install -m 0755 netboot /usr/local/bin/netboot
sudo install -m 0644 examples/netboot.service /etc/systemd/system/netboot.service
sudo systemctl daemon-reload
sudo systemctl enable --now netboot
```

`systemctl status netboot` says whether it runs, and `journalctl --unit netboot` shows its log.

The firewall, with `ufw` as on Ubuntu:

```bash
sudo ufw allow 8080/tcp
sudo ufw allow 67,69,4011/udp
```

With `firewalld`, as on Fedora and the Red Hat family:

```bash
sudo firewall-cmd --permanent --add-port=8080/tcp --add-port=67/udp --add-port=69/udp --add-port=4011/udp
sudo firewall-cmd --reload
```

**A newer version:**

```bash
sudo install -m 0755 netboot /usr/local/bin/netboot
sudo install -m 0644 examples/netboot.service /etc/systemd/system/netboot.service
sudo systemctl daemon-reload
sudo systemctl restart netboot
```

**To remove it.** The folders with its settings and with what it keeps stay until you delete them:

```bash
sudo systemctl disable --now netboot
sudo rm /etc/systemd/system/netboot.service /usr/local/bin/netboot
```

**Without systemd**, have whatever starts your services start `netboot` in a folder of its own that
has `examples/.env.example` in it as `.env`. It need not be root, but then the file has to be
allowed to listen on ports below 1024, again after each update:

```bash
sudo setcap cap_net_bind_service=+ep /usr/local/bin/netboot
```

## macOS

```bash
sudo install -d -m 0700 -o daemon -g daemon /usr/local/var/netboot
sudo test -e /usr/local/var/netboot/.env || sudo install -m 0600 -o daemon -g daemon examples/.env.example /usr/local/var/netboot/.env
sudo install -d /usr/local/bin
sudo install -m 0755 netboot /usr/local/bin/netboot
sudo xattr -c /usr/local/bin/netboot
sudo install -m 0644 examples/io.github.gonetboot.netboot.plist /Library/LaunchDaemons/
sudo launchctl bootstrap system /Library/LaunchDaemons/io.github.gonetboot.netboot.plist
```

macOS does not start a downloaded program that Apple has not checked. `xattr` takes away the note
that it was downloaded.

`sudo launchctl print system/io.github.gonetboot.netboot` says whether it runs, and its log is
`/usr/local/var/netboot/netboot.log`. DHCP cannot run while Internet Sharing is on, because that has
the port.

If the firewall is on under System Settings, Network:

```bash
sudo /usr/libexec/ApplicationFirewall/socketfilterfw --add /usr/local/bin/netboot
sudo /usr/libexec/ApplicationFirewall/socketfilterfw --unblockapp /usr/local/bin/netboot
```

**A newer version:**

```bash
sudo install -m 0755 netboot /usr/local/bin/netboot
sudo xattr -c /usr/local/bin/netboot
sudo launchctl kickstart -k system/io.github.gonetboot.netboot
```

**To remove it.** `/usr/local/var/netboot` stays until you delete it:

```bash
sudo launchctl bootout system/io.github.gonetboot.netboot
sudo rm /Library/LaunchDaemons/io.github.gonetboot.netboot.plist /usr/local/bin/netboot
```

## FreeBSD

As root:

```sh
pw useradd netboot -d /nonexistent -s /usr/sbin/nologin -c Netboot
install -d /usr/local/bin
install -d -m 0700 -o netboot -g netboot /var/db/netboot
test -e /var/db/netboot/.env || install -m 0600 -o netboot -g netboot examples/.env.example /var/db/netboot/.env
install -m 0755 netboot /usr/local/bin/netboot
install -m 0755 examples/netboot.rc /usr/local/etc/rc.d/netboot
```

Only root may listen on ports below 1024, and Netboot does not run as root. This gives its user the
ones for DHCP, TFTP, HTTP and HTTPS, and leaves the others to root:

```sh
sysrc -f /boot/loader.conf mac_portacl_load=YES
kldload mac_portacl
cat >> /etc/sysctl.conf <<END
net.inet.ip.portrange.reservedhigh=0
security.mac.portacl.rules=uid:`id -u netboot`:udp:67,uid:`id -u netboot`:udp:69,uid:`id -u netboot`:tcp:80,uid:`id -u netboot`:tcp:443
END
service sysctl start
```

Then start it:

```sh
sysrc netboot_enable=YES
service netboot start
```

`service netboot status` says whether it runs, and its log is in `/var/log/messages`.

**A newer version:**

```sh
install -m 0755 netboot /usr/local/bin/netboot
install -m 0755 examples/netboot.rc /usr/local/etc/rc.d/netboot
service netboot restart
```

**To remove it.** `/var/db/netboot` stays until you delete it:

```sh
service netboot stop
sysrc -x netboot_enable
rm /usr/local/etc/rc.d/netboot /usr/local/bin/netboot
```

## Windows

In PowerShell, opened as an administrator:

```powershell
$program = "$env:ProgramFiles\Netboot"
$data = "$env:ProgramData\Netboot"
New-Item -ItemType Directory -Force $program, $data | Out-Null
icacls $data /inheritance:r /grant "*S-1-5-18:(OI)(CI)F" "*S-1-5-32-544:(OI)(CI)F" "*S-1-5-19:(OI)(CI)M"
if (-not (Test-Path "$data\.env")) { Copy-Item examples\.env.example "$data\.env" }
Unblock-File netboot.exe
Copy-Item netboot.exe $program

$action = New-ScheduledTaskAction -Execute "$program\netboot.exe" -WorkingDirectory $data
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 1)
$account = New-ScheduledTaskPrincipal -UserId LOCALSERVICE -LogonType ServiceAccount
$settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit 0 -MultipleInstances IgnoreNew `
  -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask Netboot -Action $action -Trigger $trigger -Principal $account -Settings $settings
New-NetFirewallRule -DisplayName Netboot -Program "$program\netboot.exe" -Direction Inbound -Action Allow
Start-ScheduledTask Netboot
```

That is a scheduled task. Windows looks every minute whether Netboot runs, and starts it when it does
not, so it is there again after a restart, with nobody signed in. It runs as Local Service, an account
that may do little. Only that, the system and administrators can read what is in
`C:\ProgramData\Netboot`, because passwords are in there.

`Get-ScheduledTask Netboot` says whether it runs. Its log is on its pages, under Settings, Logs. If
it does not start, this shows why:

```powershell
cd "$env:ProgramData\Netboot"
& "$env:ProgramFiles\Netboot\netboot.exe"
```

On a Windows Server that has the role DHCP Server, leave DHCP in Netboot off, because both want port
67. The role Windows Deployment Services wants the port of TFTP as well, so that has to be on another
computer.

**A newer version:**

```powershell
Disable-ScheduledTask Netboot
Stop-ScheduledTask Netboot
Unblock-File netboot.exe
Copy-Item netboot.exe "$env:ProgramFiles\Netboot"
Enable-ScheduledTask Netboot
Start-ScheduledTask Netboot
```

`Disable-ScheduledTask` keeps Windows from starting it again in the meantime.

**To remove it.** `C:\ProgramData\Netboot` stays until you delete it:

```powershell
Stop-ScheduledTask Netboot
Unregister-ScheduledTask Netboot -Confirm:$false
Remove-NetFirewallRule -DisplayName Netboot
Remove-Item -Recurse "$env:ProgramFiles\Netboot"
```

## Docker

On Linux:

```bash
docker run --detach --name netboot --restart unless-stopped --network host \
  --volume netboot:/data gonetboot/netboot
```

It has to be on the network of the computer itself, because a machine that has no address yet asks
everybody on its network. On macOS and Windows, Docker is in a virtual machine with a network of its
own, so set up the program itself there.

Settings go before the name of the image, each as `--env`, such as `--env DB_DRIVER=postgres`. What
Netboot keeps is in the volume `netboot`.

**A newer version**, and then the command from above again:

```bash
docker pull gonetboot/netboot
docker rm --force netboot
```

## Behind a proxy

A proxy can have HTTPS for Netboot, with your certificate and beside your other sites. For HTTPS alone
it needs none: [it can do that itself](https://github.com/gonetboot/netboot#its-pages-over-https).

Only browsers and scripts come through the proxy, at port 443. Machines go to Netboot itself, at port
80, because many of them have no HTTPS while they boot, and TFTP and DHCP pass through no web proxy.
So nothing that happens to the proxy can stop an install.

**First, in Netboot**, while you still open its pages at port 8080. Until it knows the proxy, it
refuses whatever somebody changes through it.

1. Under Settings, Network boot, open “Where they listen”, and enter `:80` as “HTTP for machines”.
2. Under Settings, General, enter `127.0.0.1` as “Proxies in front of it”, or the address of the
   computer that the proxy is on.
3. In its [settings file](#where-everything-is), change `ADDR` to `127.0.0.1:8080`, and restart it.
   From then on its pages can only be opened through the proxy. When that is on another computer,
   leave `ADDR` as it is, and have the firewall let only that one through to port 8080.
4. In the firewall, open 80 TCP for machines and 443 TCP for browsers. 8080 need not be open any more.

**Then, the proxy.** Each of these is all that it takes on the same computer. Change
`netboot.example.com` to the name that people open, and the files to those of your certificate.

| | |
|---|---|
| HAProxy | [`proxy/haproxy.cfg`](proxy/haproxy.cfg) |
| nginx | [`proxy/nginx.conf`](proxy/nginx.conf) |
| Caddy | [`proxy/Caddyfile`](proxy/Caddyfile) |
| Apache | [`proxy/apache.conf`](proxy/apache.conf) |
| Traefik | [`proxy/traefik/traefik.yaml`](proxy/traefik/traefik.yaml) and [`proxy/traefik/netboot.yaml`](proxy/traefik/netboot.yaml) |

**At last**, open Netboot at its new address, and turn on “Send browsers to https://…” where you
entered the port for machines. Whoever types the name without `https://` gets to the pages then.

When something else on the computer needs port 80, give machines another one, such as `:8081`. If it
is your own DHCP server that sends them to Netboot, it has to name that port as well.

Any other proxy will do too, if it

- passes on `Host` as it came, says who asks in `X-Forwarded-For`, and says `https` in
  `X-Forwarded-Proto`. Without that everybody seems to be where the proxy is, and shares the few
  tries at a password that one address has.
- does not limit how large a file is, nor how long it takes to send. The image of a system can be
  many GB.
- passes on a file as it comes, and does not wait until it has all of it.

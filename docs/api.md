# What a script can ask

Everything that the interface does, it does by asking the server, and a script can ask for the
same. This is all there is to ask for. A test keeps the list complete, and sends the server
every example that is in here.

The interface has it too, under Settings, API docs: with the address of your server in it, and with
each example as a command and as a task for Ansible.

## Beginning

Whoever has an account makes a token under Settings, API tokens. It can do as much as its owner
or less, so give it the least that will do. It is sent along with every request:

```bash
curl --header "Authorization: Bearer $TOKEN" http://10.20.0.5:8080/api/v1/auth/me
```

- Every address begins with `/api/v1`, which the lists below leave out. `:id` is the number that a
  thing has, which is in every answer about it.
- Requests and answers are JSON. A field that there is not is refused, so nobody has to wonder why
  a misspelled one did nothing.
- What a viewer may read, an operator and an admin may read too, and what an operator may do, an
  admin may.
- A list is in `items`. It is never `null`, only empty.
- `PATCH` changes what is in the request and leaves the rest as it is. A list, or a set of names and
  values, takes the place of the one that was there.
- Times are in UTC, such as `2000-12-24T17:21:32.12Z`.

### A first machine

This has a machine called `web01` install Debian 13, on a server that has that and a group which
boots it. The number of the group is in the answer to `GET /groups`.

```http
POST /api/v1/machines

{
  "name": "web01",
  "group_id": 1,
  "interfaces": [
    { "name": "eth0", "mac": "52:54:00:12:34:56", "address": "10.20.0.21" }
  ]
}
```

> [!WARNING]
> A machine that is added with something to boot, by itself or by its group, installs that the next
> time it boots from the network, **and an install wipes its disk**. Send one that is installed
> already to its own disk before it boots: `POST /machines/own-disk`.

Have it boot from the network, and ask how it is doing until `state` is `installed`, or until it is
one of those that need somebody:

```bash
curl --header "Authorization: Bearer $TOKEN" http://10.20.0.5:8080/api/v1/machines/1
```

| `state` | |
|---|---|
| `nothing` | Neither it nor its group says what it boots |
| `ready` | It installs or starts something when it next boots |
| `booting` | It has its boot script, and has not asked for its answer file |
| `installing` | `percent` and `minutes_left` say how far it is, as far as that can be told |
| `installed` | It is done, and boots from its own disk |
| `own_disk` | It boots from its own disk, and nothing was installed on it from here |
| `cannot_boot` | **It needs somebody.** What it is set to is not finished, and `lacks` says what is missing. Or its installer cannot read the answer file that it gets, and `reason` says so |
| `stopped` | **It needs somebody.** The install did not get to its end, and `reason` says why |
| `silent` | **It needs somebody.** It has been installing for two hours, and nothing was heard of it |

An installed machine is installed again only when somebody asks for it, like this. The answer says
how many will, and in `not_asked` which will not and why.

```http
POST /api/v1/machines/install

{ "ids": [1] }
```

Somebody else can have set a machine to another system since you looked. Say what each of them boots
as far as you know, by its `id`, and those that boot something else by now are left alone:
`{"ids": [1, 2], "boot_entries": {"1": 1, "2": 1}}`.

### When something goes wrong

The status says so, and the answer says what it was: in a sentence for
people, in a word for the script, and field by field where the request was at fault. This is about a
machine whose first interface was to have the MAC `52:54:00:70:00`.

```json
{
  "error": "interfaces.0.mac: A MAC has six parts, and this has five.",
  "code": "invalid",
  "fields": { "interfaces.0.mac": "A MAC has six parts, and this has five." },
  "request_id": "RVDFEHJMU5QTHT5ZEIT632XCVS"
}
```

| `code` | Status | |
|---|---|---|
| `bad_request` | 400 | It cannot be read, or has a field that there is not |
| `unauthorized` | 401 | The token is not one, has run out or was revoked |
| `forbidden` | 403 | The token may not do that, or only somebody who is signed in may |
| `password_change_required` | 403 | Whoever the token is of has to choose a password first |
| `not_found` | 404 | There is no such thing |
| `method_not_allowed` | 405 | The address does something, but not that |
| `conflict` | 409 | There is one like it already, or somebody else has changed it meanwhile |
| `in_use` | 409 | Something else still needs it, and the sentence says what |
| `too_large` | 413 | It is longer than such a request may be |
| `invalid` | 422 | It can be read, and `fields` says what is wrong with it |
| `too_many_requests` | 429 | Wait as long as the header `Retry-After` says |
| `internal` | 500 | The log of the server says why, beside the same `request_id` |
| `unavailable` | 503 | The database does not answer. Try again later |

### What a script cannot do

Accounts, passwords, sessions, tokens and the settings of Sign-in are for people who are signed in.
A token that got into the wrong hands could otherwise be made to last.

Only the first account of a new server is there for a script to make. It is an admin, and whoever
asks first has it, for 30 minutes after each start:

```bash
curl --json '{ "username": "alice", "password": "maple-harbor-lantern" }' http://10.20.0.5:8080/api/v1/auth/setup
```

## Ansible

Its own module `ansible.builtin.uri` is all that it takes. This playbook adds the machines that it
names, changes those that are there to what it says, and waits until they are installed. A machine
that is installed does not install again because of it, so it can run as often as you like.

```yaml
- name: Machines in Netboot
  hosts: localhost
  gather_facts: false

  vars:
    netboot: http://10.20.0.5:8080/api/v1
    machines:
      - name: web01
        group: Web
        interfaces:
          - name: eth0
            mac: "52:54:00:12:34:56"
            address: 10.20.0.21

  module_defaults:
    ansible.builtin.uri:
      headers:
        Authorization: "Bearer {{ netboot_token }}"
      body_format: json
      status_code: [200, 201]

  tasks:
    - name: Ask which groups there are
      ansible.builtin.uri:
        url: "{{ netboot }}/groups"
      register: known_groups

    - name: Ask which machines there are
      ansible.builtin.uri:
        url: "{{ netboot }}/machines"
      register: known_machines

    - name: Add each machine, or change it
      ansible.builtin.uri:
        url: "{{ netboot }}/machines{{ '/' ~ there.id if there else '' }}"
        method: "{{ 'PATCH' if there else 'POST' }}"
        body: "{{ {'name': item.name, 'group_id': group.id, 'interfaces': item.interfaces} }}"
      vars:
        there: "{{ known_machines.json['items'] | selectattr('name', 'equalto', item.name) | first | default({}) }}"
        group: "{{ known_groups.json['items'] | selectattr('name', 'equalto', item.group) | first }}"
      loop: "{{ machines }}"
      loop_control:
        label: "{{ item.name }}"
      register: told
      changed_when: told.status == 201 # it was added

    - name: Wait until each of them is installed
      ansible.builtin.uri:
        url: "{{ netboot }}/machines/{{ item.json.id }}"
      loop: "{{ told.results }}"
      loop_control:
        label: "{{ item.json.name }}"
      register: machine
      until: machine.json.state not in ['ready', 'booting', 'installing']
      retries: 120
      delay: 30
      failed_when: machine.json.state not in ['installed', 'own_disk']
```

Keep the token in a vault, or give it along: `ansible-playbook netboot.yml -e netboot_token=…`. An
operator’s token is enough for this.

Networks, groups and boot entries go the same way, with the requests that are listed for each of
them. To bring a whole server to what one file says, there is
[`netboot apply`](../README.md#the-inventory-as-a-file).

## Machines

| | At least | |
|---|---|---|
| `GET /machines` | viewer | All of them, and the groups that one can be in |
| `POST /machines` | operator | Add one |
| `POST /machines/several` | operator | Add up to 1,000, as `{"machines": […]}`: all of them or none |
| `GET /machines/:id` | viewer | All there is to say of one |
| `PATCH /machines/:id` | operator | Change one |
| `DELETE /machines/:id` | operator | Forget one, with all that happened to it |
| `GET /machines/:id/preview` | operator | What it would be sent: its boot script and its answer file |
| `POST /machines/install` | operator | Have machines install what they boot, which wipes their disks |
| `POST /machines/start` | operator | Have machines start what they boot, those that install nothing by it |
| `POST /machines/own-disk` | operator | Have machines boot from their own disks |
| `POST /machines/boot-entry` | operator | Set what machines boot, `{"ids": […], "boot_entry_id": 1}`. None does until it is asked to |
| `POST /machines/group` | operator | Move machines into a group, `{"ids": […], "group_id": 1}`, or out of all with `null` |
| `POST /machines/delete` | operator | Forget machines |
| `POST /machines/:id/did-finish` | operator | Say that an install went well of which nothing was heard |
| `GET /strangers` | viewer | The machines that asked to boot and that nobody has added |
| `DELETE /strangers/:mac` | operator | Take one off that list, until it asks again |

What a machine can be told. It needs a `name`, and a `mac` for each of its interfaces.

```http
POST /api/v1/machines

{
  "name": "db01",
  "comment": "The one with the large disks",
  "stage": "production",
  "hostname": "db01.example.net",
  "group_id": null,
  "boot_entry_id": 1,
  "template_id": null,
  "cmdline": "console=ttyS0,115200",
  "variables": { "disk": "/dev/nvme0n1", "timezone": "Europe/Berlin" },
  "interfaces": [
    {
      "name": "eth0",
      "mac": "52:54:00:12:34:57",
      "address": "10.20.0.22",
      "fixed": true,
      "gateway": "10.20.0.1",
      "mtu": 9000,
      "dns_name": "db01.lab.example.net",
      "vlan": 0,
      "ipv6_address": "2001:db8::22",
      "ipv6_prefix": 64,
      "ipv6_gateway": "2001:db8::1",
      "primary": true
    },
    { "name": "eth1", "mac": "52:54:00:12:34:58", "next_free_on": 1 }
  ]
}
```

| | |
|---|---|
| `stage` | `development`, `testing`, `staging`, `production` or `retired`, for answer files to go by |
| `hostname` | Without one, its name and the domain of its network |
| `boot_entry_id` | With `null`, it boots what its group does |
| `template_id` | The answer file that it gets, whatever its group and its boot entry have. With `null`, it gets [theirs](#which-answer-file-a-machine-gets) |
| `cmdline` | Goes after what its boot entry and its group add to the kernel's command line |
| `variables` | What its answer file is told, before what its group, its boot entry and the install defaults say. Whoever is not to read a secret one finds its name in `hidden_variables` |
| `interfaces` | Take the place of all that it has |
| `fixed` | The installed system is told to use `address`. Without it, it asks by DHCP |
| `gateway`, `mtu` | Those of its network, where they are left out |
| `ipv6_address` | The installed system is told to use it too, and then goes by no router’s word |
| `dns_name`, `vlan` | Only answer files of your own use them |
| `next_free_on` | In place of an `address`, the number of a network. It gets the next one there that nobody has, or with `next_free_after` the first beyond that |
| `primary` | It boots over this one, and its hostname belongs to it |

## Groups

| | At least | |
|---|---|---|
| `GET /groups` | viewer | All of them, with their machines |
| `POST /groups` | operator | Add one |
| `GET /groups/:id` | viewer | One of them |
| `PATCH /groups/:id` | operator | Change one |
| `DELETE /groups/:id` | operator | Delete one that no machine is in |
| `POST /groups/:id/install` | operator | Have its machines install what they boot, which wipes their disks |
| `POST /groups/:id/start` | operator | Have its machines start what they boot, those that install nothing by it |
| `POST /groups/:id/own-disk` | operator | Have its machines boot from their own disks |

```http
POST /api/v1/groups

{
  "name": "Database",
  "description": "Three to a cluster",
  "boot_entry_id": 1,
  "template_id": null,
  "cmdline": "",
  "variables": { "filesystem": "ext4" },
  "paused": false
}
```

With a `template_id`, its machines [get that answer file](#which-answer-file-a-machine-gets) in place
of the one that comes with what they boot.

While a group is `paused`, none of its machines boots from the network. They are sent to their own
disks, and do what they were asked to once it is not.

## Networks

| | At least | |
|---|---|---|
| `GET /networks` | viewer | All of them, and which of their addresses are in use |
| `POST /networks` | operator | Add one |
| `GET /networks/:id` | viewer | One of them, and who has which address |
| `PATCH /networks/:id` | operator | Change one |
| `DELETE /networks/:id` | operator | Delete one that no machine has its address on |
| `GET /networks/:id/free` | viewer | The next address that nobody has, or `?count=` of them. With `?group_id=`, beside those of a group, and with `?after=`, beyond an address |
| `DELETE /networks/:id/leases/:lease_id` | operator | Have an address given out again that was set aside |

```http
POST /api/v1/networks

{
  "name": "Office",
  "comment": "Third floor",
  "subnet": "10.30.0.0/24",
  "gateway": "10.30.0.1",
  "name_servers": ["10.30.0.53"],
  "domain": "office.example.net",
  "mtu": 0,
  "range_from": "10.30.0.100",
  "range_to": "10.30.0.199"
}
```

The range is what is given out by DHCP, where Netboot does that.

The first and the last address of a network and its gateway are reserved. No machine can have one of
them, and they are neither free nor given out. Nor is the address of a name server, of this network
or of another, but a machine can be told to have that one. Among the `addresses` of a network they
are of the `kind` `network`, `broadcast`, `gateway` and `name_server`. The other kinds are `server`,
which is Netboot itself, `machine`, `lease`, and `aside` for what is given to nobody for a while
because something else answered to it.

## Boot entries

| | At least | |
|---|---|---|
| `GET /boot-entries` | viewer | All of them, with the machines that boot them |
| `POST /boot-entries` | operator | Add one. It need not be finished: `lacks` says what is missing |
| `GET /boot-entries/:id` | viewer | One of them |
| `PATCH /boot-entries/:id` | operator | Change one |
| `DELETE /boot-entries/:id` | operator | Delete one that nothing is set to |
| `POST /boot-entries/:id/preview` | operator | What a machine would be sent that boots it: `{"machine_id": 1}`, and in `changes` what is to be different |
| `GET /boot-entries/:id/editions` | viewer | The systems that its image of Windows can install |

A system that is fetched under Media brings its own. This is one by hand:

```http
POST /api/v1/boot-entries

{
  "name": "Debian 13, my way",
  "description": "With a kernel of our own",
  "icon": "debian",
  "arch": "x86_64",
  "method": "linux",
  "kernel": "/media/our-debian/linux",
  "initrds": ["/media/our-debian/initrd.gz"],
  "shim": "/media/our-debian/shim.efi",
  "cmdline": "auto=true priority=critical url={{ autoinstall_url }}",
  "template_id": 1,
  "variables": {}
}
```

| `method` | What it boots | |
|---|---|---|
| `linux` | A kernel | `kernel`, `initrds`, `cmdline`, and `shim`, which vouches for the kernel to machines that have Secure Boot on |
| `wimboot` | Windows PE | `files`, a path or an address by the name that Windows knows each file by, and `wimboot_args` |
| `iso` | An image, read over the network like a disc | `image` |
| `ipxe` | A script for iPXE | `script` |

With a `template_id`, a machine that boots it installs by itself. Its answer file is at
`{{ autoinstall_url }}`, which the command line has to say in whatever way the installer asks for.

### Which answer file a machine gets

Its own, or else its group’s, or else the one of its boot entry. Whichever that is, it is the
`template` of the machine, and `from` says who has it: `machine`, `group` or `boot_entry`.

What makes nothing of an answer file, such as a memory test, is started without one. For the rest,
`reads` of a boot entry is the format that its installer reads. A machine that is set to another boot
entry than its group does not get the group’s file where that is in another format. Any other file
in a wrong format is not replaced by one that would fit: the machine is `cannot_boot` then, and boots
from its own disk until somebody has chosen another one.

## Media

| | At least | |
|---|---|---|
| `GET /media` | viewer | The systems that are here or on their way |
| `POST /media` | operator | Get one. It goes on after the answer |
| `GET /media/:id` | viewer | One of them: `state` is `coming`, `ready` or `failed`, and `boot_entry` the entry that came with it |
| `DELETE /media/:id` | operator | Remove one that nothing boots, with its files and its boot entries |
| `PUT /media/:id/image` | operator | Send the image of one that is to be uploaded. It is the whole body |
| `POST /media/:id/again` | operator | Get one once more, from where it came, or as `source` and `from` say |
| `POST /media/:id/cancel` | operator | Stop getting one |
| `GET /media/store` | viewer | What there is to get, in which versions and for which processors |
| `GET /media/images` | viewer | The images that somebody has put into the folder for them on the server |
| `GET /media/bootloaders` | viewer | What machines load first, and what is missing of it |
| `POST /media/bootloaders` | operator | Get the bootloaders. It goes on after the answer |
| `GET /drivers` | viewer | The drivers that Windows is given beside its own |
| `POST /drivers` | operator | Add the drivers in some files, which are the parts of a form |
| `DELETE /drivers/:driver` | operator | Remove one, by its `id` |

While a system is `coming`, `came` and `all` say how much of it is here in bytes, and `seconds_left`
how long the rest takes, when that can be told. An image that is to take the place of another waits
for the machines that still install from the one that is here, and `waiting_for` has their names.

`source` says where a system comes from:

| `source` | | `from` |
|---|---|---|
| `mirror` | Whoever makes it, for a system that `mirror` is true of in the store | |
| `address` | An image at an address | That address |
| `server` | An image in the folder for them on the server | What it is called there |
| `upload` | An image that the script sends | What it is called |

What the store does not know is `"system": "other"`, with a `name`, a `version` and an `icon` that the
script gives it. An image is uploaded in two requests. The first says what comes and how large it is,
and the second is the image:

```http
POST /api/v1/media

{
  "system": "debian",
  "version": "13",
  "arch": "x86_64",
  "source": "upload",
  "from": "debian-13-netinst.iso",
  "bytes": 790626304
}
```

```bash
curl --header "Authorization: Bearer $TOKEN" --upload-file debian-13-netinst.iso \
  http://10.20.0.5:8080/api/v1/media/1/image
```

Drivers for Windows are only sent once, and every Windows that is installed gets the right ones. The
file is a ZIP or the image of a disc, with any number of drivers in it, or it is one of the files of
a single driver, with the others as further parts of the form:

```bash
curl --header "Authorization: Bearer $TOKEN" --form file=@virtio-win.iso \
  http://10.20.0.5:8080/api/v1/drivers
```

The answer has in `added` what is here now, and in `left_out` which drivers in the file are of no use,
and why. One driver can have `variants`, each for the Windows of the build in `since` and those after
it. What is sent again takes the place of what was here for the same build.

## Templates

| | At least | |
|---|---|---|
| `GET /templates` | viewer | All answer files, each with how it begins |
| `POST /templates` | operator | Add one |
| `GET /templates/:id` | viewer | One of them, whole |
| `PATCH /templates/:id` | operator | Change one |
| `DELETE /templates/:id` | operator | Delete one that nothing uses |
| `POST /templates/:id/preview` | operator | Fill one in for a machine: `{"machine_id": 1}`, and in `changes` what is to be different |
| `GET /templates/:id/variables` | viewer | What each machine has that gets it, by the names of the variables, and who says so |
| `GET /snippets` | viewer | All pieces that answer files include |
| `POST /snippets` | operator | Add one |
| `GET /snippets/:id` | viewer | One of them, whole |
| `PATCH /snippets/:id` | operator | Change one |
| `DELETE /snippets/:id` | operator | Delete one that nothing includes |
| `GET /starters` | viewer | The files that Netboot comes with, and what there is of each here |
| `GET /starters/:name` | viewer | What one of them says in this version |
| `POST /starters` | operator | Put back those that were deleted, `{"names": ["debian-preseed"]}` |
| `GET /formats/:format` | viewer | What a file in a format can say |
| `POST /formats/:format/read` | viewer | What a file says already, and what is wrong with it: `{"body": "…"}` |
| `POST /formats/:format/place` | operator | How a file has to change to say something: `{"body": "…", "directive": "…", "values": {}}`, with a `line` for what it says there already. It changes nothing |
| `POST /formats/:format/take-out` | operator | How a file has to change to say it no more: `{"body": "…", "directive": "…", "line": 1}`. It changes nothing |

```http
POST /api/v1/templates

{
  "name": "debian-small",
  "comment": "Nothing but SSH",
  "format": "preseed",
  "body": "d-i passwd/root-login boolean true\n"
}
```

The formats are `preseed`, `kickstart`, `cloud-init`, `autoyast`, `unattend`, `ignition` and `other`, and
of a snippet also `any`. An answer about one of them has a `version`. Send it back with a change, and
nothing is written over what somebody else has saved meanwhile: that is a `conflict` then.

## Activity

| | At least | |
|---|---|---|
| `GET /auth/me` | viewer | Who a token is of, and what it may do |
| `POST /auth/sign-out` | viewer | Nothing, for a token: it stays until it is revoked |
| `GET /overview` | viewer | What installs now, who needs somebody, and the machines in their groups |
| `GET /status` | viewer | How many there are of everything, whether TFTP and DHCP run, and who asks |
| `GET /search` | viewer | What has `?q=` in its name, and machines that have it in a MAC or an address: how many, and the first five of each |
| `GET /events` | viewer | What happened, the newest first: to `?machine_id=`, to those in `?group_id=`, or of a `?kind=`. There are 50 at a time, or `?limit=` up to 500, and `next` is the `?before=` that goes on from there |
| `GET /installs/days` | viewer | How many installs ended on each of the last 30 days, with `?time_zone=Europe/Berlin` |
| `GET /logs` | admin | The newest 300 lines of the log: only warnings and errors with `?level=warn`, only machines that boot with `?boots=true`, those that have `?search=`, and web requests too with `?requests=true` |

An event is `added`, `to_install`, `to_start`, `booted`, `started`, `finished`, `stopped`, `own_disk` or
`stranger`. They are kept for 90 days.

## Settings

| | At least | |
|---|---|---|
| `GET /settings/install` | operator | The install defaults, which every answer file is told |
| `PATCH /settings/install` | operator | Change some of them, and leave the others. `null` takes one away |
| `GET /settings/general` | admin | How the server is reached, what it writes down, and what it was started with |
| `PATCH /settings/general` | admin | Change `public_url`, `trusted_proxies`, `log_level` or `log_requests` |
| `POST /settings/metrics-token` | admin | Have the metrics take a token, which is only in this answer |
| `DELETE /settings/metrics-token` | admin | Let anybody read them again |
| `GET /settings/network-boot` | admin | How machines find this server, and whether TFTP and DHCP run, and HTTP where machines have that for themselves |
| `PATCH /settings/network-boot` | admin | Change that: `dhcp_mode` is `off`, `proxy` or `server`, and `http_addr` a port with only what machines fetch |
| `POST /settings/network-boot` | admin | Try again to start what does not run |
| `GET /settings/https` | admin | Whether the pages come over HTTPS as well, at which port, and what the certificate says |
| `PATCH /settings/https` | admin | Turn it on or off, bring a certificate, or have browsers sent there |

```http
PATCH /api/v1/settings/install

{ "variables": { "timezone": "Europe/Berlin", "ntp_server": "time.example.net", "keymap": null } }
```

`root_password_crypted` and `user_password_crypted` take the password itself, here and wherever else
there are variables. Netboot keeps only a hash of it, which is what it answers with. A hash that you
have already stays as it is.

The values of the other settings are always text, `"true"` and `"false"` too.

The pages can come over HTTPS as well, at port 443 unless `https_addr` says another. Netboot makes a
certificate when nobody brings one, such as once it was renewed: `https_certificate` is PEM, with
those of its chain after it, and `https_private_key` is PEM too. That one is kept encrypted and is in
no answer. It can be left out when the certificate is of the same key as before. Only what comes over
HTTPS itself can have browsers sent there, with `https_redirect`.

```http
PATCH /api/v1/settings/https

{ "https_enabled": "true", "https_addr": "8443" }
```

```http
PATCH /api/v1/settings/general

{ "public_url": "https://netboot.example.net", "log_level": "debug" }
```

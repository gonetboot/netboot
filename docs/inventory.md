# The inventory as a file

`netboot export` writes what you have set up as YAML, and `netboot apply` makes a server match such
a file. How to run them, as a service and in Docker too, is in the
[README](../README.md#inventory-as-a-file). This is what the file says, and what applying one does.

## What is in it

The networks, snippets, templates, boot entries, groups, machines and install defaults. Starter
files are only in it once somebody has changed them, because every server has them.

Accounts, settings, leases and history are not in it, nor the systems that machines boot. After
applying a file, Netboot names the systems that still have to be fetched.

The same inventory always gives the same file, so in Git a diff shows what has changed.

## Writing one yourself

It can have as little in it as you like. This one is for a server that has a boot entry called
Debian 13:

```yaml
version: 1

networks:
  - name: Lab
    subnet: 10.20.0.0/24
    gateway: 10.20.0.1
    name_servers: [10.20.0.53]

machines:
  - name: web01
    boot_entry: Debian 13
    interfaces:
      - name: eth0
        mac: "52:54:00:12:34:56"
        address: 10.20.0.21
```

`netboot apply --dry-run` shows what a file would change, and changes nothing.

## What applying it does

- **All or nothing.** A file is applied completely or not at all, and you see everything that is
  wrong with it at once.
- **No disk is erased unless you allow it.** A new machine starts from its own disk first. A file
  that would make another machine install is refused, and names it. `--install` allows both.
- **The file is all that a machine or a network has.** `web01` has no `group` here, so afterwards it
  is in none.
- **What is not in the file stays** on the server, unless you add `--prune`. That only removes the
  kinds of things that the file has, so this one leaves all groups alone.

What a machine boots next is not in the file, because Netboot changes that itself after each
install.

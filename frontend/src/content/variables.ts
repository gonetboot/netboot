// SPDX-License-Identifier: Apache-2.0

// What an answer file asks for by a name, in plain words, and what holds for a machine of which nobody has said it. A file
// can have something else to say about that, and then that counts.
export interface Variable {
  what: string;
  without?: string;
}

export const VARIABLES: Record<string, Variable> = {
  // ---- what somebody sets, on the page of a machine, a group or a boot entry, or in the install defaults
  timezone: { what: "Time zone", without: "UTC" },
  windows_timezone: { what: "Time zone, as Windows calls it", without: "UTC" },
  locale: { what: "Language and locale", without: "en_US.UTF-8" },
  keymap: { what: "Keyboard layout", without: "us" },
  ntp_server: { what: "Time server", without: "what the system comes with" },
  filesystem: { what: "File system of the root partition", without: "xfs" },
  disk: { what: "The disk to install onto", without: "the one it finds" },
  disk_type: { what: "Which kind of disk to look for", without: "any" },
  disk_passphrase: { what: "Passphrase of the disk", without: "none, so somebody is asked" },
  windows_disk: { what: "The disk to install onto, by its number in Windows", without: "the one it finds" },
  mirror_host: { what: "Package mirror", without: "the usual one" },
  mirror_path: { what: "Its directory", without: "the usual one" },
  security_host: { what: "Where security updates are", without: "the usual place" },
  repo_url: { what: "Where packages come from", without: "what its command line names" },
  proxy: { what: "Proxy", without: "none" },
  packages: { what: "More packages", without: "none" },
  post_kernel_options: { what: "Kernel options of the installed system", without: "none" },
  root_password_crypted: { what: "Root’s password, as a hash", without: "none, so only a key gets in" },
  root_authorized_keys: { what: "SSH keys that may sign in as root", without: "none" },
  user_password_crypted: { what: "The password of that account, as a hash", without: "none, so only a key gets in" },
  ubuntu_pro_token: { what: "Token of Ubuntu Pro", without: "none" },
  domain: { what: "Domain", without: "that of its network" },
  windows_admin_password: { what: "The Administrator’s password", without: "none, so Windows stops and asks" },
  windows_user_password: { what: "The password of that account", without: "none" },
  windows_product_key: { what: "Product key", without: "none, so it is activated later" },
  windows_image: { what: "Which edition of Windows", without: "the first in the image" },
  windows_join_user: { what: "Who joins machines to the domain", without: "nobody, so it is not joined" },
  windows_join_password: { what: "The password that it joins with", without: "none, so it is not joined" },

  // ---- what Netboot knows by itself
  name: { what: "Its name here" },
  display_name: { what: "Its name here" },
  hostname: { what: "Its hostname" },
  fqdn: { what: "Its hostname, with the domain" },
  comment: { what: "The comment on its page" },
  arch: { what: "Its processor" },
  stage: { what: "What it is for" },
  uefi: { what: "Whether it starts with UEFI" },
  firmware: { what: "What it starts with" },
  gateway: { what: "Gateway of its network" },
  name_servers: { what: "Name servers of its network" },
  primary_interface: { what: "Its first network card" },
  interface_names: { what: "Its network cards" },
  "primary.name": { what: "Its first network card" },
  "primary.mac_address": { what: "MAC address of its first network card" },
  "primary.ip_address": { what: "Address of its first network card" },
  "primary.netmask": { what: "Netmask of that address" },
  "primary.prefix": { what: "Netmask of that address, as a number" },
  "primary.cidr": { what: "That address, with its network" },
  "primary.network": { what: "The network that it is on" },
  "primary.network_cidr": { what: "The network that it is on" },
  "group.name": { what: "Its group" },
  "boot_entry.name": { what: "What it boots" },
};

// SPDX-License-Identifier: Apache-2.0

import { LOGOS } from "@/content/logos";

// What a machine can boot has the logo of whoever makes it, or one of Bootstrap's icons, on the colour that _tokens.scss
// has for it (nb-of-debian). The server keeps the names: a boot entry has one of these.
export interface Look {
  logo?: string;
  icon?: string;
}

const LOOKS: Record<string, Look> = {
  windows: { icon: "windows" },
  // What nobody's logo is right for.
  rescue: { icon: "life-preserver" },
  firmware: { icon: "cpu" },
  memory: { icon: "memory" },
  disk: { icon: "hdd" },
  shell: { icon: "terminal" },
  other: { icon: "disc" },
};
for (const [name, logo] of Object.entries(LOGOS)) LOOKS[name] = { logo };

// lookOf is how a system is drawn. One that this version has never heard of is drawn as something else to boot.
export function lookOf(system: string): Look & { name: string } {
  const name = system in LOOKS ? system : "other";
  return { name, ...LOOKS[name] };
}

export const DRAWN = Object.keys(LOOKS);

// Several systems read the same kind of answer file, and this is on its sheet. No boot entry has it.
LOOKS.coreos = { icon: "box-seam" };

// What each is called where somebody picks one. Those that are nobody's logo come first: whatever is made by hand is
// mostly one of them.
export const CALLED: Record<string, string> = {
  rescue: "Rescue",
  firmware: "Firmware",
  memory: "Memory",
  disk: "Disk",
  shell: "Shell",
  other: "Other",
  debian: "Debian",
  ubuntu: "Ubuntu",
  rhel: "RHEL",
  centos: "CentOS",
  rocky: "Rocky",
  almalinux: "AlmaLinux",
  fedora: "Fedora",
  opensuse: "openSUSE",
  alpine: "Alpine",
  arch: "Arch",
  proxmox: "Proxmox",
  windows: "Windows",
};

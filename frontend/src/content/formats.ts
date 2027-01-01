// SPDX-License-Identifier: Apache-2.0

// The formats that answer files are written in, by the names that the server has for them, in the order that they are
// offered in. A snippet can be for all of them (any).
export type Format = "preseed" | "kickstart" | "cloud-init" | "autoyast" | "unattend" | "ignition" | "other";
export type SnippetFormat = Format | "any";

export interface About {
  name: string;
  whose: string; // installer it is for, in few words
  reader: string; // the same in full, as in "read by …"
  offered: string; // what that is called where somebody chooses it
  begins: string; // what a new one is
  system: string; // whose picture a file has, where nothing says it better
  nests?: boolean; // a line belongs to what it is in, so that no snippet can go in just anywhere
}

export const FORMATS: Record<Format, About> = {
  preseed: {
    name: "Preseed",
    whose: "Debian",
    reader: "the installer of Debian",
    offered: "Debian",
    begins: "A Preseed that installs onto one disk, ready to change.",
    system: "debian",
  },
  kickstart: {
    name: "Kickstart",
    whose: "RHEL, Rocky, AlmaLinux and Fedora",
    reader: "the installer of RHEL, Rocky, AlmaLinux, CentOS Stream and Fedora",
    offered: "Red Hat’s family",
    begins: "A Kickstart that installs onto one disk, ready to change.",
    system: "rhel",
  },
  "cloud-init": {
    name: "Cloud-init",
    whose: "Ubuntu’s server installer",
    reader: "Ubuntu’s server installer",
    offered: "Ubuntu",
    begins: "A Cloud-init file that installs onto one disk, ready to change.",
    system: "ubuntu",
    nests: true,
  },
  autoyast: {
    name: "AutoYaST",
    whose: "openSUSE and SLES",
    reader: "the installer of openSUSE and SLES",
    offered: "openSUSE",
    begins: "An AutoYaST profile that installs onto one disk, ready to change.",
    system: "opensuse",
    nests: true,
  },
  unattend: {
    name: "unattend.xml",
    whose: "Windows Setup",
    reader: "Windows Setup",
    offered: "Windows",
    begins: "An unattend.xml that sets Windows up the first time it starts, ready to change.",
    system: "windows",
    nests: true,
  },
  ignition: {
    name: "Ignition",
    whose: "CoreOS and Flatcar",
    reader: "CoreOS and Flatcar, the first time they start",
    offered: "CoreOS, Flatcar",
    begins: "An Ignition file that sets a machine up the first time it starts, ready to change.",
    system: "coreos",
    nests: true,
  },
  other: {
    name: "Other",
    whose: "",
    reader: "whatever asks for it",
    offered: "Another",
    begins: "An empty file, for an installer that reads something else.",
    system: "other",
  },
};

// Who reads a file in another format, by the system that it installs.
const OTHERS: Record<string, string> = {
  proxmox: "Proxmox VE’s installer",
  opensuse: "openSUSE’s installer",
  alpine: "Alpine, run from memory",
  arch: "Arch’s live system",
};

// forWhom says whose installer reads a file: For Debian.
export function forWhom(format: Format, system: string): string {
  const whose = format === "other" ? OTHERS[system] : FORMATS[format].whose;
  return whose ? `For ${whose}` : "Plain text";
}

// readBy says it with what the file is written in: Preseed, for Debian.
export const readBy = (format: Format, system: string): string =>
  format === "other" ? forWhom(format, system) : `${FORMATS[format].name}, for ${FORMATS[format].whose}`;

// pictureOf is whose picture it has: that of the system that it installs, and that of whoever reads its format where
// nobody can say which that is.
export const pictureOf = (format: Format, system: string): string => system || FORMATS[format].system;

export const formatName = (format: SnippetFormat): string => (format === "any" ? "Any format" : FORMATS[format].name);

// writtenIn is what somebody writes who writes one: Kickstart with Jinja. What is for all of them is mostly a script.
export function writtenIn(format: SnippetFormat): string {
  const name = format === "any" ? "Shell" : format === "other" ? "Plain text" : FORMATS[format].name;
  return `${name} with Jinja`;
}

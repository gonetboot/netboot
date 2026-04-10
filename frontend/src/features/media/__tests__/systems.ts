// SPDX-License-Identifier: Apache-2.0

import type { DOMWrapper } from "@vue/test-utils";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { signedIn, type Answer } from "@/__tests__/server";
import type { Bootloaders, Images, Offer, SystemInFull } from "@/features/media/api";
import { useToastsStore } from "@/stores/toasts";

// What a server has and can get, for the tests of the page and of its windows.

// systemOf is a system that is here from its mirror, unless it says something else.
export function systemOf(id: number, name: string, more: Partial<SystemInFull> = {}): SystemInFull {
  return {
    id,
    name,
    slug: name.toLowerCase().replace(/ /g, "-"),
    system: "debian",
    version: "13",
    arch: "x86_64",
    icon: "debian",
    source: "mirror",
    from: "https://deb.debian.org/debian/dists/trixie",
    by: "alice",
    files: 2,
    bytes: 48e6,
    note: "",
    state: "ready",
    reason: "",
    again: null,
    came: 48e6,
    all: 48e6,
    unpacking: false,
    seconds_left: null,
    started_at: "2000-11-30T20:12:00Z",
    ended_at: "2000-11-30T20:13:00Z",
    boot_entry_id: id,
    machine_count: 0,
    machines: [],
    groups: [],
    boot_entries: [{ id, name }],
    ...more,
  };
}

// comingOf is one that has just begun to come, and failedOf one that did not get here.
const notHere = { files: 0, bytes: 0, came: 0, all: 0, boot_entry_id: null, boot_entries: [] };
export const comingOf = (id: number, name: string, more: Partial<SystemInFull> = {}): SystemInFull =>
  systemOf(id, name, { ...notHere, state: "coming", ended_at: null, ...more });
export const failedOf = (id: number, name: string, more: Partial<SystemInFull> = {}): SystemInFull =>
  systemOf(id, name, { ...notHere, state: "failed", reason: "deb.debian.org does not answer.", ...more });

export const DEBIAN = systemOf(1, "Debian 13", { machine_count: 6 });
export const MEMTEST = systemOf(2, "Memtest86+ 7", {
  system: "other",
  version: "7",
  icon: "memory",
  source: "upload",
  from: "memtest.iso",
  by: "ben",
  bytes: 6e6,
});

const PRESEED = { id: 1, name: "debian-preseed" };
const from = (host: string, bytes: number, ...arches: ("x86_64" | "aarch64")[]): Offer["releases"][0]["arches"] =>
  arches.map((arch) => ({ arch, host, bytes }));
export const OFFERS: Offer[] = [
  {
    id: "debian",
    label: "Debian",
    icon: "debian",
    mirror: true,
    releases: [
      {
        version: "13",
        name: "Debian 13",
        codename: "Trixie",
        ended: false,
        template: PRESEED,
        arches: from("deb.debian.org", 53e6, "x86_64", "aarch64"),
      },
      {
        version: "12",
        name: "Debian 12",
        codename: "Bookworm",
        ended: false,
        template: null,
        arches: from("deb.debian.org", 0, "x86_64", "aarch64"),
      },
      {
        version: "11",
        name: "Debian 11",
        codename: "Bullseye",
        ended: true,
        template: PRESEED,
        arches: from("", 0, "x86_64"),
      },
    ],
  },
  {
    id: "arch",
    label: "Arch Linux",
    icon: "arch",
    mirror: true,
    releases: [
      {
        version: "rolling",
        name: "Arch Linux",
        codename: "",
        ended: false,
        template: null,
        arches: from("geo.mirror.pkgbuild.com", 190e6, "x86_64"),
      },
    ],
  },
  {
    id: "windows-server",
    label: "Windows Server",
    icon: "windows",
    mirror: false,
    releases: ["2025", "2022"].map((version) => ({
      version,
      name: `Windows Server ${version}`,
      codename: "",
      ended: false,
      template: { id: 2, name: "windows-unattend" },
      arches: from("", 0, "x86_64"),
    })),
  },
  { id: "other", label: "Something else", icon: "other", mirror: false, releases: [] },
];

// loadersOf is the bootloaders, of which these are missing.
const FILES = ["undionly.kpxe", "snponly.efi", "ipxe.efi", "snponly-arm64.efi", "ipxe-arm64.efi", "wimboot"];
export const loadersOf = (missing: string[] = [], last: Bootloaders["last"] = null): Bootloaders => ({
  files: FILES.map((name) => ({
    file: `ipxe/${name}`,
    for: "UEFI",
    windows: name === "wimboot",
    here: !missing.includes(name),
  })),
  hosts: ["boot.ipxe.org", "github.com"],
  last,
});
export const ALL_LOADERS = FILES;

export const IMAGES: Images = {
  folder: "/data/iso",
  items: [
    { name: "server-2025-x64.iso", bytes: 5.6e9, at: "2000-12-22T10:00:00" },
    { name: "firmware-2000-11.iso", bytes: 412e6, at: "2000-11-28T10:00:00" },
  ],
};

export const ALL = "GET /media";

// open opens the page of a server that has these systems. The page of a machine belongs to another feature, and is only led
// to from here.
export async function open(systems: SystemInFull[], more: Record<string, Answer> = {}): Promise<Opened> {
  const page = await openApp("/", {
    "GET /auth": signedIn({ role: "operator" }),
    [ALL]: { items: systems },
    ...Object.fromEntries(systems.map((one) => [`${ALL}/${one.id}`, one])),
    "GET /media/bootloaders": loadersOf(),
    "GET /media/store": { items: OFFERS },
    "GET /media/images": IMAGES,
    ...more,
  });
  page.router.addRoute({ path: "/machines/:id", name: "machine", component: { render: () => null } });
  await page.router.push("/media");
  await settled();
  return page;
}

// read is what is written there, with a space between what stands beside or under each other.
export const read = (part: Pick<DOMWrapper<Element>, "html">): string =>
  part
    .html()
    .replace(/<[^>]*>|&nbsp;/g, " ")
    .replace(/\s+/g, " ")
    .trim();
export const said = (): [string, string?][] =>
  useToastsStore().items.map(({ words, more }) => (more ? [words, more] : [words]));

// tile is the one of a system, by what begins it.
export function tile(page: Opened, name: string): DOMWrapper<Element> {
  const found = page.app.findAll("main .card").find((one) => one.find("h2").exists() && one.get("h2").text() === name);
  if (!found) throw new Error(`there is no ${name} in: ${page.app.text()}`);
  return found;
}

// pressOn presses a button that has a name to be heard, or an item of the menu of a tile.
export async function pressOn(page: Opened, name: string): Promise<void> {
  await page.app.get(`[aria-label="${name}"]`).trigger("click");
  await settled();
}
export async function choose(page: Opened, name: string, item: string): Promise<void> {
  const found = tile(page, name)
    .findAll(".dropdown-item")
    .find((one) => one.text() === item);
  await found!.trigger("click");
  await settled();
}

// inWindow is what a window says, and whether there is one.
export const opened = (page: Opened): boolean => page.app.find("dialog").exists();
export const inWindow = (page: Opened, what: string): string => read(page.app.get(`dialog ${what}`));
export const wrong = (page: Opened): string[] => page.app.findAll("dialog .invalid-feedback").map((one) => one.text());

// SPDX-License-Identifier: Apache-2.0

import type { DOMWrapper } from "@vue/test-utils";

import type { Opened } from "@/__tests__/app";
import { machineOf } from "@/__tests__/fleet";
import type { Answer } from "@/__tests__/server";
import type { AnswerFile, BootEntry, MachineEvent } from "@/api/types";
import type { EventKind } from "@/content/events";
import type { State } from "@/content/states";
import type { Card, Fleet, GroupOfThem, Install, Listed, MachineInFull, Stranger } from "@/features/machines/api";
import type { NetworkInFull } from "@/features/networks/api";
import { useToastsStore } from "@/stores/toasts";
import { toTheSecond } from "@/utils/time";

// The machines of the tests for these pages, on December 23 at 2:32 PM.

export const at = (hour: number, minute = 0, second = 0): string =>
  new Date(2000, 11, 23, hour, minute, second).toISOString();

// asShown is what is sent of machines that are to install or start what they boot: which, and what that is on the page.
export const asShown = (...machines: Listed[]): unknown => ({
  ids: machines.map(({ id }) => id),
  boot_entries: Object.fromEntries(machines.map(({ id, boot_entry_id }) => [id, boot_entry_id])),
});

// ---- what there is on this server

export const entry = (id: number, name: string, icon: string, more: Partial<BootEntry> = {}): BootEntry => ({
  id,
  name,
  slug: icon,
  description: "",
  icon,
  arch: "x86_64",
  method: "linux",
  lacks: [],
  installs: true,
  template: { id, name: `${icon}-answers`, format: "preseed" },
  reads: "preseed",
  usual_minutes: 7,
  machines: [],
  ...more,
});
export const ONLY_STARTS = { installs: false, template: null, reads: null, usual_minutes: null };
export const DEBIAN = entry(1, "Debian 13", "debian");
export const ROCKY = entry(2, "Rocky Linux 9", "rocky", {
  template: { id: 2, name: "rocky-answers", format: "kickstart" },
  reads: "kickstart",
  usual_minutes: 9,
});
export const MEMTEST = entry(3, "Memtest86+ 7", "memory", ONLY_STARTS);
export const RESCUE = entry(4, "Rescue shell", "rescue", { ...ONLY_STARTS, lacks: ["kernel"] });

export const ENTRIES = [DEBIAN, MEMTEST, RESCUE, ROCKY]; // by their names
export const WEBS: AnswerFile = { id: 8, name: "web-preseed", format: "preseed" };
export const FILES = [DEBIAN.template!, ROCKY.template!, WEBS];
export const UNREAD = "web-preseed is a preseed file, and Rocky Linux 9 reads a Kickstart file.";

export const group = (
  id: number,
  name: string,
  boots: BootEntry | null,
  more: Partial<GroupOfThem> = {},
): GroupOfThem => ({
  id,
  name,
  boot_entry: boots && { id: boots.id, name: boots.name, icon: boots.icon },
  template: null,
  paused: false,
  ...more,
});
export const STORAGE = group(1, "Storage", ROCKY);
export const WEB = group(3, "Web servers", DEBIAN);
export const EMPTY = group(6, "Databases", null);

const STARTED: State[] = ["booting", "installing", "silent", "stopped", "installed"]; // to install, once
let made = 0;
// A machine that boots one of them, by its own choice or its group's.
export function machine(
  name: string,
  of: GroupOfThem | null,
  boots: BootEntry | null,
  state: State = "installed",
  more: Partial<Listed> = {},
): Listed {
  const id = ++made;
  const installed = !!boots?.installs && state !== "ready";
  const file = boots?.template;
  return {
    ...machineOf(name, state, {
      id,
      group_id: of?.id ?? null,
      boot_entry_id: boots?.id ?? null,
      icon: boots?.icon ?? "",
      system: boots?.name ?? "",
      template: file && { ...file, from: "boot_entry", wrong: "" },
      installs: !!file,
      usual_minutes: boots?.usual_minutes ?? null,
      lacks: state === "cannot_boot" ? boots!.lacks : [],
      last_install: installed ? boots.name : "",
    }),
    installed_at: installed ? "2000-11-30T20:12:00Z" : null,
    at: STARTED.includes(state) ? "2000-11-30T20:12:00Z" : null,
    mac: `52:54:00:4a:10:${String(id).padStart(2, "0")}`,
    address: `10.20.0.${id}`,
    ...more,
  };
}
export const BENCH01 = machine("bench01", null, MEMTEST, "own_disk", { address: "" });
export const CEPH01 = machine("ceph01", STORAGE, ROCKY);
export const NO_DISK = "It found no disk to install on.";
export const CEPH02 = machine("ceph02", STORAGE, ROCKY, "stopped", { at: at(14, 6), reason: NO_DISK });
export const KIOSK = machine("kiosk-lobby", null, null, "nothing", { address: "" });
export const WEB01 = machine("web01", WEB, DEBIAN);
export const WEB02 = machine("web02", WEB, DEBIAN, "ready");
export const WEB03 = machine("web03", WEB, DEBIAN, "installing", { at: at(14, 28), percent: 57, minutes_left: 3 });
export const WEB04 = machine("web04", WEB, DEBIAN, "installed", { installed_at: at(9) });
export const WEB05 = machine("web05", WEB, MEMTEST, "own_disk");
export const MACHINES = [BENCH01, CEPH01, CEPH02, KIOSK, WEB01, WEB02, WEB03, WEB04, WEB05];
export const FLEET: Fleet = { items: MACHINES, groups: [EMPTY, STORAGE, WEB] };

export const STRANGERS: Stranger[] = [
  { mac: "9c:6b:00:1e:42:a7", address: "10.20.0.151", times: 3, first_at: at(14, 11), last_at: at(14, 30) },
  { mac: "9c:6b:00:1e:42:b1", address: "", times: 1, first_at: at(14, 26), last_at: at(14, 26) },
];

// ---- one of them, with all there is to know

export const SERVERS: NetworkInFull = {
  id: 1,
  name: "Servers",
  comment: "",
  subnet: "10.20.0.0/24",
  gateway: "10.20.0.1",
  name_servers: [],
  domain: "example.net",
  mtu: 0,
  range_from: "",
  range_to: "",
  addresses: MACHINES.filter(({ address }) => address).map((one) => ({
    address: one.address,
    kind: "machine",
    machine_id: one.id,
    machine: one,
    mac: one.mac,
    hostname: "",
    lease_id: null,
    until: null,
  })),
};
export const UPLINK: NetworkInFull = {
  ...SERVERS,
  id: 2,
  name: "Uplink",
  subnet: "192.0.2.0/30",
  gateway: "192.0.2.1",
  domain: "",
  addresses: [],
};
export const ON_SERVERS = { id: 1, name: "Servers", subnet: "10.20.0.0/24" };
export const card = (more: Partial<Card> = {}): Card => ({
  name: "eno1",
  mac: "52:54:00:4a:10:0b",
  address: "",
  fixed: false,
  gateway: "",
  mtu: 0,
  dns_name: "",
  vlan: 0,
  ipv6_address: "",
  ipv6_prefix: 0,
  ipv6_gateway: "",
  primary: true,
  network: null,
  ...more,
});

// An install that ended after three and a half minutes.
export const install = (more: Partial<Install> = {}): Install => ({
  system: "Debian 13",
  outcome: "finished",
  reason: "",
  bootloader_at: at(14, 3, 2),
  started_at: at(14, 3, 15),
  answered_at: at(14, 3, 29),
  ended_at: at(14, 6, 41),
  restarted_at: null,
  ...more,
});
export function inFull(of: Listed, more: Partial<MachineInFull> = {}): MachineInFull {
  const boots = ENTRIES.find(({ id }) => id === of.boot_entry_id);
  const its = FLEET.groups.find(({ id }) => id === of.group_id);
  const { mac, address } = of;
  return {
    ...of,
    comment: "",
    stage: "production",
    hostname: "",
    fqdn: address ? `${of.name}.example.net` : of.name,
    group: its ? { id: its.id, name: its.name, paused: its.paused, cmdline: "", others: 0, others_installed: 0 } : null,
    boot_entry: boots ? { id: boots.id, name: boots.name, method: boots.method, lacks: boots.lacks } : null,
    own_choice: its?.boot_entry?.id !== boots?.id,
    own_template: null,
    next_boot: of.state === "ready" ? "system" : "own_disk",
    cmdline: "",
    variables: {},
    hidden_variables: [],
    told: [],
    interfaces: [card(address ? { mac, address, network: ON_SERVERS } : { name: "eth0", mac })],
    install: STARTED.includes(of.state)
      ? install({
          system: of.last_install,
          outcome: of.state === "stopped" ? "stopped" : "finished",
          reason: of.reason,
        })
      : null,
    bootloader_at: null,
    last_boot_at: null,
    created_at: "2000-11-30T20:01:00Z",
    updated_at: "2000-11-30T20:01:00Z",
    ...more,
  };
}

export const second = (...time: [number, number, number?]): string => toTheSecond(new Date(at(...time)));

let happened = 0;
export const event = (kind: EventKind, when: string, more: Partial<MachineEvent> = {}): MachineEvent => ({
  id: ++happened,
  at: when,
  kind,
  machine: null,
  mac: "",
  address: "",
  system: "",
  person: "",
  detail: "",
  seconds: 0,
  ...more,
});

// answersFor is what the pages of some machines ask for.
export const answersFor = (machines: MachineInFull[], events: MachineEvent[] = []): Record<string, Answer> => ({
  "GET /networks": { items: [SERVERS, UPLINK] },
  "GET /networks/1": SERVERS,
  ...Object.fromEntries(
    machines.flatMap((one) => [
      [`GET /machines/${one.id}`, one],
      [`GET /events?machine_id=${one.id}&limit=8`, { items: events }],
    ]),
  ),
});

// ---- what a page says

export const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
export const texts = (within: Opened | DOMWrapper<Element>, of: string): string[] =>
  ("app" in within ? within.app : within).findAll(of).map((one) => plain(one.text()));
export const said = (): [string, string?][] =>
  useToastsStore().items.map(({ words, more }) => (more ? [words, more] : [words]));

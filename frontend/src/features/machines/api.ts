// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { AnswerFile, Machine, MachineEvent, Named, Sent } from "@/api/types";
import type { Method } from "@/content/methods";
import type { Values } from "@/utils/values";

// Everybody may look at the machines, and operators say what they do.

// A machine as the list of all has it, by the interface that it boots over.
export interface Listed extends Machine {
  mac: string;
  address: string; // nothing where it takes whatever it is given
}

// A group that machines can be in, whether or not any is.
export interface GroupOfThem extends Named {
  boot_entry: (Named & { icon: string }) | null; // for each of its machines that names none of its own
  template: AnswerFile | null; // likewise, in place of the one that the boot entry comes with
  paused: boolean; // none of them boots from the network, whatever it is set to
}

export interface Fleet {
  items: Listed[]; // by their names
  groups: GroupOfThem[];
}
export const getFleet = (): Promise<Fleet> => call("GET", "/machines");

// ---- one of them, with all there is to know

export interface MachineInFull extends Listed {
  comment: string;
  stage: Stage;
  hostname: string; // that it was told to have, and nothing where that follows from its name
  fqdn: string; // what it calls itself in the end, with its domain
  group: GroupItIsIn | null;
  boot_entry: WhatItBoots | null;
  own_choice: boolean; // it names that itself, and does not go by its group
  own_template: AnswerFile | null; // that it names itself, whether or not what it boots takes one
  next_boot: "system" | "own_disk";
  cmdline: string;
  variables: Values;
  hidden_variables: string[]; // the names of those that are secret, for whoever may not read them
  told: Told[];
  interfaces: Card[]; // the one that it boots over is among them
  install: Install | null; // the last one
  bootloader_at: string | null; // when it last asked for that, and for its boot script
  last_boot_at: string | null;
  created_at: string;
  updated_at: string;
}

export const STAGES = ["development", "testing", "staging", "production", "retired"] as const;
export type Stage = (typeof STAGES)[number];

export interface GroupItIsIn extends Named {
  paused: boolean;
  cmdline: string;
  others: number; // besides this one
  others_installed: number; // and how many of those are
}

export interface WhatItBoots extends Named {
  method: Method;
  lacks: string[]; // what is still to be said before a machine can boot it
}

// Something that its answer file is told, by whoever has the last word on it.
export interface Told {
  name: string;
  value: string;
  hidden: boolean; // it is a secret, and has no value here
  from: "server" | "boot_entry" | "group" | "machine";
}

// One of its interfaces. What is empty, or 0, is as its network has it.
export interface Card {
  name: string;
  mac: string;
  address: string; // nothing where it takes whatever it is given
  fixed: boolean; // the machine sets the address itself, and does not ask for it
  gateway: string;
  mtu: number;
  dns_name: string;
  vlan: number;
  ipv6_address: string;
  ipv6_prefix: number;
  ipv6_gateway: string;
  primary: boolean; // it boots over this one
  network: (Named & { subnet: string }) | null; // that the address is of
}

// How far an install came, a step after another.
export interface Install {
  system: string;
  outcome: "" | "finished" | "stopped" | "replaced";
  reason: string;
  bootloader_at: string | null;
  started_at: string; // when it fetched its boot script
  answered_at: string | null; // when it fetched its answer file
  ended_at: string | null;
  restarted_at: string | null; // when it came back from its own disk
}

export const getMachine = (id: number | string): Promise<MachineInFull> => call("GET", `/machines/${id}`);

// getHappened is the last that happened to a machine.
export const getHappened = (id: string): Promise<MachineEvent[]> =>
  call<{ items: MachineEvent[] }>("GET", `/events?machine_id=${id}&limit=8`).then(({ items }) => items);

export const previewMachine = (id: number): Promise<Sent> => call("GET", `/machines/${id}/preview`);

// What is left out stays as it is.
export interface MachineRequest {
  name?: string;
  comment?: string;
  stage?: Stage;
  hostname?: string;
  group_id?: number | null; // null for none
  boot_entry_id?: number | null; // null where it boots what its group does
  template_id?: number | null; // null where that comes from its group, or from what it boots
  cmdline?: string;
  variables?: Values;
  interfaces?: CardRequest[]; // in place of all that it has
}
// In place of an address one can be given the next of a network that nobody has: beside those of its group, or after
// another one.
export type CardRequest = Partial<Omit<Card, "network">> & { next_free_on?: number; next_free_after?: string };
export const changeMachine = (id: number, changes: MachineRequest): Promise<MachineInFull> =>
  call("PATCH", `/machines/${id}`, changes);

// Added is a machine that has just been added, with the address that it was given, if any.
export interface Added extends Named {
  mac: string;
  address: string;
}
export const addMachine = (wanted: MachineRequest): Promise<Added> => call("POST", "/machines", wanted);
// addMachines adds all of them or none. What is wrong with one is said by its place: machines.2.name.
export const addMachines = (machines: MachineRequest[]): Promise<Added[]> =>
  call<{ items: Added[] }>("POST", "/machines/several", { machines }).then(({ items }) => items);

// didFinish is for an install of which nothing was heard, or which came back before it had said that it was done.
export const didFinish = (id: number): Promise<void> => call("POST", `/machines/${id}/did-finish`);

// ---- what can be done with several, all of them or none

// Asked is how many machines will do what was asked of all of them, and which will not.
export interface Asked {
  asked: number;
  not_asked: (Named & { why: string })[];
}
// The one has those install that do, over what is on their disks. The other has those start what they boot that only start,
// and wipes nothing. Somebody agrees to that by what the page shows, so it is said what each of them boots there: the server
// leaves alone what was set to something else in the meantime.
type Shown = Pick<Machine, "id" | "boot_entry_id">;
const asShown = (machines: Shown[]): unknown => ({
  ids: machines.map(({ id }) => id),
  boot_entries: Object.fromEntries(machines.map(({ id, boot_entry_id }) => [id, boot_entry_id])),
});
export const install = (machines: Shown[]): Promise<Asked> => call("POST", "/machines/install", asShown(machines));
export const start = (machines: Shown[]): Promise<Asked> => call("POST", "/machines/start", asShown(machines));
export const toOwnDisks = (ids: number[]): Promise<void> => call("POST", "/machines/own-disk", { ids });

// Without an entry each boots what its group does, and without a group it is in none.
export const setEntry = (ids: number[], boot_entry_id: number | null): Promise<void> =>
  call("POST", "/machines/boot-entry", { ids, boot_entry_id });
export const setGroup = (ids: number[], group_id: number | null): Promise<void> =>
  call("POST", "/machines/group", { ids, group_id });
export const deleteMachines = (ids: number[]): Promise<void> => call("POST", "/machines/delete", { ids });

// ---- machines that asked to boot, and that nobody has added

export interface Stranger {
  mac: string;
  address: string; // that it asked from, if any
  times: number;
  first_at: string;
  last_at: string;
}
export const getStrangers = (): Promise<Stranger[]> =>
  call<{ items: Stranger[] }>("GET", "/strangers").then(({ items }) => items);
export const forget = (mac: string): Promise<void> => call("DELETE", `/strangers/${mac}`);

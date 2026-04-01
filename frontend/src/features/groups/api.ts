// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { BootEntry, Machine, MachineEvent, Named } from "@/api/types";
import type { Values } from "@/utils/values";

// Machines that boot the same, set in one place. Everybody may look, and operators say what that is.

// A group as the list has it.
export interface Group extends Named {
  description: string;
  boot_entry: (Named & { icon: string }) | null; // for each of its machines that names none of its own
  paused: boolean; // none of them boots from the network, whatever it is set to
  machines: Machine[];
}

// A group as its own page has it, with what it adds for all of them.
export interface GroupInFull extends Group {
  cmdline: string; // after that of the boot entry
  variables: Values; // over those of the boot entry
  hidden_variables: string[]; // the names of those that are secret, for whoever may not read them
  created_at: string;
  updated_at: string;
}

export const getGroups = (): Promise<Group[]> => call<{ items: Group[] }>("GET", "/groups").then(({ items }) => items);
export const getGroup = (id: string): Promise<GroupInFull> => call("GET", `/groups/${id}`);

// What is left out stays as it is, and is empty in a new one.
export interface GroupRequest {
  name?: string;
  description?: string;
  boot_entry_id?: number | null; // null for none
  cmdline?: string;
  variables?: Values;
  paused?: boolean;
}
export const addGroup = (wanted: GroupRequest): Promise<GroupInFull> => call("POST", "/groups", wanted);
export const changeGroup = (id: number, changes: GroupRequest): Promise<GroupInFull> =>
  call("PATCH", `/groups/${id}`, changes);
export const deleteGroup = (id: number): Promise<void> => call("DELETE", `/groups/${id}`);

// Asked is how many machines of a group will do what was asked of all of them, and which will not.
export interface Asked {
  asked: number;
  not_asked: (Named & { why: string })[];
}
// The one has those install that do, over what is on their disks. The other has those start what they boot that only start,
// and wipes nothing.
export const installAll = (id: number): Promise<Asked> => call("POST", `/groups/${id}/install`);
export const startAll = (id: number): Promise<Asked> => call("POST", `/groups/${id}/start`);
export const sendToOwnDisks = (id: number): Promise<void> => call("POST", `/groups/${id}/own-disk`);

export const getEntries = (): Promise<BootEntry[]> =>
  call<{ items: BootEntry[] }>("GET", "/boot-entries").then(({ items }) => items);

// lately is the last that happened to any machine in a group.
export const getLately = (id: string): Promise<MachineEvent[]> =>
  call<{ items: MachineEvent[] }>("GET", `/events?group_id=${id}&limit=5`).then(({ items }) => items);

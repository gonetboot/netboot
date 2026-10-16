// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { Machine, MachineEvent } from "@/api/types";
import type { EventKind } from "@/content/events";

// What goes on now, and what happened before.

// The first of so many machines, as many as a tile has room for. Those that need somebody are among them.
export interface Some {
  count: number;
  machines: Machine[];
}
export interface GroupInShort extends Some {
  id: number;
  name: string;
  boot_entry: { id: number; name: string; icon: string } | null;
  paused: boolean; // none of its machines boots from here
  installed: number; // how many of them are
}
// A machine that asked to boot and that nobody has added.
export interface Stranger {
  mac: string;
  address: string;
  times: number;
  first_at: string;
  last_at: string;
}

export interface Overview {
  machines: number;
  installing: Some; // the next to be done first
  needing: Some; // somebody to look after them, the last to do so first
  groups: GroupInShort[];
  alone: Some; // in no group
  last_installed: Machine | null;
  strangers: { count: number; items: Stranger[] }; // the last to ask first
  begun: boolean; // a machine has booted from here
  can_boot: boolean; // until then: there is something that one could
}

export const getOverview = (): Promise<Overview> => call("GET", "/overview");

export interface InstallDay {
  date: string; // such as 2000-12-23
  finished: number;
  stopped: number;
}
export interface Installs {
  days: InstallDay[]; // the last of which is today
  usual_minutes: number | null; // that one takes, if any went well
}

// getInstalls is how many ended on each of the last 30 days, which begin and end where the browser is.
export function getInstalls(): Promise<Installs> {
  const { timeZone } = new Intl.DateTimeFormat().resolvedOptions();
  return call("GET", `/installs/days?time_zone=${encodeURIComponent(timeZone)}`);
}

// Part is some of what happened, the newest first.
export interface Part {
  items: MachineEvent[];
  next: number | null; // the event that it goes on before, unless this is the end
}

// getEvents reads what is of these kinds, or everything where there are none, and only of the machines in a group.
export function getEvents(look: { kinds: EventKind[]; group?: number; limit: number; before?: number }): Promise<Part> {
  const asked = new URLSearchParams({ limit: `${look.limit}` });
  if (look.before) asked.set("before", `${look.before}`);
  if (look.group) asked.set("group_id", `${look.group}`);
  for (const kind of look.kinds) asked.append("kind", kind);
  return call("GET", `/events?${asked}`);
}

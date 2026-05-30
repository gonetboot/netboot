// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { MachineEvent } from "@/api/types";
import type { EventKind } from "@/content/events";

// What goes on now, and what happened before.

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
export function getEvents(look: { kinds: EventKind[]; group?: string; limit: number; before?: number }): Promise<Part> {
  const asked = new URLSearchParams({ limit: `${look.limit}` });
  if (look.before) asked.set("before", `${look.before}`);
  if (look.group) asked.set("group_id", look.group);
  for (const kind of look.kinds) asked.append("kind", kind);
  return call("GET", `/events?${asked}`);
}

// SPDX-License-Identifier: Apache-2.0

import type { Machine } from "@/api/types";
import type { State } from "@/content/states";

// machineOf is a machine for a test, which is installed with Debian unless it says something else.
export function machineOf(name: string, state: State = "installed", more: Partial<Machine> = {}): Machine {
  return {
    id: 1,
    name,
    group_id: null,
    boot_entry_id: 1,
    icon: "debian",
    system: "Debian 13",
    template: { id: 1, name: "debian-preseed", format: "preseed", from: "boot_entry", wrong: "" },
    installs: true,
    usual_minutes: 7,
    state,
    at: "2000-11-30T20:12:00Z",
    percent: 0,
    minutes_left: null,
    lacks: [],
    reason: "",
    last_install: "Debian 13",
    installed_at: "2000-11-30T20:12:00Z",
    ...more,
  };
}

// SPDX-License-Identifier: Apache-2.0

import type { State } from "@/content/states";

// What several features read.

// A machine as every page shows it: what it boots, and how it is doing.
export interface Machine {
  id: number;
  name: string;
  group_id: number | null;
  // By its own choice or its group's. The icon and the name are that entry's.
  boot_entry_id: number | null;
  icon: string;
  system: string;
  installs: boolean; // that installs by itself, and does not only start
  state: State;
  at: string | null; // when it began to install, or when that ended
  percent: number; // how far an install has come
  minutes_left: number | null; // if anybody can say
  lacks: string[]; // what its boot entry has not, when it cannot boot
  reason: string; // why its installer stopped
  installed_at: string | null;
}

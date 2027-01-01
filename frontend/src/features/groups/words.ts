// SPDX-License-Identifier: Apache-2.0

import type { BootEntry } from "@/api/types";
import type { Group } from "@/features/groups/api";
import { count, sentence } from "@/utils/words";

// about says how many machines are in a group, and what somebody wrote about it.
export const about = ({ machines, description }: Pick<Group, "machines" | "description">): string =>
  [machines.length ? `${count(machines.length, "machine")}.` : "No machines yet.", description && sentence(description)]
    .filter(Boolean)
    .join(" ");

// EACH_DECIDES is what there is to choose for a group that does not say what its machines boot.
export const EACH_DECIDES = { name: "Each decides", says: "for itself" };

// asTheEntry is the choice to leave the answer file to what the machines of a group boot, by what comes of that. Of an entry
// that is chosen nothing more is known at first.
export function asTheEntry(chosen: boolean, entry: BootEntry | undefined): string {
  if (!chosen) return "As their boot entries say";
  if (!entry) return "As the boot entry says";
  if (entry.reads === null) return "None";
  return entry.template ? `As the boot entry says: ${entry.template.name}` : "None: they stop and ask";
}

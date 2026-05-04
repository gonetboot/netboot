// SPDX-License-Identifier: Apache-2.0

import type { Group } from "@/features/groups/api";
import { count, sentence } from "@/utils/words";

// about says how many machines are in a group, and what somebody wrote about it.
export const about = ({ machines, description }: Pick<Group, "machines" | "description">): string =>
  [machines.length ? `${count(machines.length, "machine")}.` : "No machines yet.", description && sentence(description)]
    .filter(Boolean)
    .join(" ");

// EACH_DECIDES is what there is to choose for a group that does not say what its machines boot.
export const EACH_DECIDES = { name: "Each decides", says: "for itself" };

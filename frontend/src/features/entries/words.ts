// SPDX-License-Identifier: Apache-2.0

import type { BootEntry } from "@/api/types";
import { count } from "@/utils/words";

// boots says how many machines boot it.
export const boots = ({ machines }: Pick<BootEntry, "machines">): string =>
  machines.length ? `${count(machines.length, "machine boots", "machines boot")} it` : "Nobody boots it yet";

// SPDX-License-Identifier: Apache-2.0

import type { BootEntry } from "@/api/types";
import { count, listed } from "@/utils/words";

// lacking says what keeps a machine from booting an entry that is not finished. A sentence can go on after it.
export const lacking = ({ lacks, method }: Pick<BootEntry, "lacks" | "method">): string =>
  method === "wimboot" ? `It still needs ${listed(lacks)}` : `It has no ${lacks.join()} yet`;

// boots says how many machines boot it.
export const boots = ({ machines }: Pick<BootEntry, "machines">): string =>
  machines.length ? `${count(machines.length, "machine boots", "machines boot")} it` : "Nobody boots it yet";

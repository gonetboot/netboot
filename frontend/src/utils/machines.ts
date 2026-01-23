// SPDX-License-Identifier: Apache-2.0

import type { Machine } from "@/api/types";
import { STATES } from "@/content/states";

// timeLeft is how long an install will take still, and nothing where nobody can say.
export const timeLeft = (machine: Pick<Machine, "minutes_left">): string =>
  machine.minutes_left ? `${machine.minutes_left} min left` : "";

// wordFor is what stands under the picture of a machine. One that is installed needs no word.
export function wordFor(machine: Pick<Machine, "state" | "minutes_left">): string {
  if (machine.state === "installed") return "";
  return (machine.state === "installing" && timeLeft(machine)) || STATES[machine.state].word;
}

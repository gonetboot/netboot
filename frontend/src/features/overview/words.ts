// SPDX-License-Identifier: Apache-2.0

import type { Machine } from "@/api/types";
import type { GroupInShort } from "@/features/overview/api";
import { lastHeard } from "@/utils/machines";
import { ago, began } from "@/utils/time";
import { count } from "@/utils/words";

// since says when the trouble with a machine began, where it is one of an install.
export function since(machine: Machine, now: Date): string {
  const { state, at, last_install } = machine;
  if (state === "stopped") return `It stopped ${began(new Date(at!), now)}.`;
  return state === "silent" ? `${lastHeard(machine, last_install)} ${began(new Date(at!), now)}.` : "";
}

// others says of the rest of a group that nothing went wrong there, where that is so.
export function others({ count: all, installed, name }: GroupInShort): string {
  if (all < 2 || installed !== all - 1) return "";
  return all === 2 ? `The other one in ${name} installed fine.` : `The other ${all - 1} in ${name} installed fine.`;
}

// lastly says that nothing installs, and what was the last that did.
export const lastly = ({ name, installed_at }: Machine, now: Date): string =>
  `Nothing is installing. The last one, ${name}, finished ${began(new Date(installed_at!), now)}.`;

// asked says how often a machine that nobody knows wanted to boot, and when it last did.
export const asked = (times: number, last: Date, now: Date): string =>
  `${times === 1 ? "Once" : count(times, "time")}, ${ago(last, now)}`;

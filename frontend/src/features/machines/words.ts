// SPDX-License-Identifier: Apache-2.0

import type { Machine, Named } from "@/api/types";
import type { GroupOfThem, Stranger } from "@/features/machines/api";
import { storyOf, type Story } from "@/utils/machines";
import { ago, briefly } from "@/utils/time";
import { count, some } from "@/utils/words";

// storyIn is how a machine is doing, in its group. That may have network boot switched off, and then there is nothing that
// the machine could be asked to do.
export function storyIn(machine: Machine, group: Pick<GroupOfThem, "name" | "paused"> | null, now: Date): Story {
  const story = storyOf(machine, now);
  if (!group?.paused) return story;
  const off = `Network boot is off for ${group.name}.`;
  const goesOn = machine.state === "booting" || machine.state === "installing";
  if (goesOn || machine.state === "nothing") return story;
  if (machine.state === "own_disk")
    return { line: story.line, said: `${off} Until it is switched on, Netboot sends it to its own disk.` };
  return { ...story, said: `${story.said} ${off}`, deed: undefined };
}

// askedToBoot is how often a machine that nobody has added wanted to boot, and since when.
export function askedToBoot({ times, first_at, last_at, address }: Stranger, now: Date): string {
  const last = ago(new Date(last_at), now);
  const asked =
    times === 1
      ? `Asked once, ${last}`
      : `Asked ${count(times, "time")} since ${briefly(new Date(first_at), now)}, last ${last}`;
  return address ? `${asked}, from ${address}` : asked;
}

// spokenOf is what a window calls the machines that it is about: one by its name, and several by how many they are.
export function spokenOf(machines: Named[]): { one: boolean; name: string; names: string } {
  const one = machines.length === 1;
  return {
    one,
    name: one ? machines[0]!.name : count(machines.length, "machine"),
    names: some(machines.map(({ name }) => name)),
  };
}

// keepingDisks is said once machines were told to keep their own disks.
export function keepingDisks(machines: Named[]): [words: string, more: string] {
  const { one, name } = spokenOf(machines);
  return one
    ? [`${name} boots from its own disk.`, "Nothing is installed on it until you ask again."]
    : [`${name} boot from their own disks.`, "Nothing is installed on them until you ask again."];
}

// asTheirGroups is the choice to leave it to the groups of machines what they boot, where they have any.
export function asTheirGroups(groups: Pick<GroupOfThem, "boot_entry">[]): { name: string; says?: string } {
  if (!groups[0]) return { name: "Nothing yet" };
  const says = groups.length > 1 ? "Each as its own" : (groups[0].boot_entry?.name ?? "Nothing yet");
  return { name: "As its group", says };
}

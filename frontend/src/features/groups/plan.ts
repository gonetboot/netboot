// SPDX-License-Identifier: Apache-2.0

import type { BootEntry, Machine } from "@/api/types";

// Plan is what comes of having all machines of a group boot what they are set to. The server decides that in the same way
// (services/groups), and this is for saying it before.
export interface Plan {
  installs: boolean; // over all that is on their disks. Where none does, they only start what they boot.
  asked: Machine[];
  boots: { name: string; answers?: string; minutes: number | null; machines: Machine[] }[]; // what most of them boot first
  left: { why: string; machines: Machine[] }[]; // as they are
}

// planOf goes by the boot entries as far as they are known. There is no plan where nobody has anything to boot.
export function planOf(machines: Machine[], entries: BootEntry[] = []): Plan | null {
  const known = new Map(entries.map((entry) => [entry.id, entry]));
  const entryOf = ({ boot_entry_id }: Machine): BootEntry | undefined => known.get(boot_entry_id ?? 0);
  const finished = (machine: Machine): boolean => !(entryOf(machine) ?? machine).lacks.length;

  const installs = machines.some((machine) => machine.installs && finished(machine));
  function whyNot(machine: Machine): string {
    if (machine.boot_entry_id === null) return "No boot entry is set.";
    if (!finished(machine)) return `${machine.system} is not finished, and can’t be started.`;
    return installs && !machine.installs ? `${machine.system} only starts, and installs nothing.` : "";
  }

  const asked = machines.filter((machine) => !whyNot(machine));
  if (!asked.length) return null;
  return {
    installs,
    asked,
    boots: gathered(asked, ({ system }) => system).map(([name, some]) => {
      const entry = entryOf(some[0]!);
      return { name, answers: entry?.template?.name, minutes: entry?.usual_minutes ?? null, machines: some };
    }),
    left: gathered(machines.filter(whyNot), whyNot).map(([why, some]) => ({ why, machines: some })),
  };
}

// gathered is machines by what is the same of some of them, the most first.
const gathered = (machines: Machine[], by: (machine: Machine) => string): [string, Machine[]][] =>
  [...Map.groupBy(machines, by)].sort(([, a], [, b]) => b.length - a.length);

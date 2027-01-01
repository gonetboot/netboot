// SPDX-License-Identifier: Apache-2.0

import type { BootEntry, Machine, Named } from "@/api/types";

// Plan is what comes of having machines boot what they are set to. The server decides that in the same way
// (services/installs), and this is for saying it before.
export interface Plan {
  installs: boolean; // over all that is on their disks. Where none does, they only start what they boot.
  asked: Machine[];
  boots: { name: string; answers?: string; minutes: number | null; machines: Machine[] }[]; // what most of them boot first
  left: { why: string; machines: Machine[] }[]; // as they are
}

// Entry is what a plan goes by of something to boot.
export type Entry = Pick<BootEntry, "id" | "lacks">;

// planOf goes by the boot entries as far as they are known, and by the groups that have network boot switched off (off).
export function planOf(machines: Machine[], entries: Entry[] = [], off: Named[] = []): Plan {
  const known = new Map(entries.map((entry) => [entry.id, entry]));
  const entryOf = ({ boot_entry_id }: Machine): Entry | undefined => known.get(boot_entry_id ?? 0);
  const finished = (machine: Machine): boolean => !(entryOf(machine) ?? machine).lacks.length;

  function whyNever(machine: Machine): string {
    if (machine.boot_entry_id === null) return "No boot entry is set.";
    if (!finished(machine)) return `${machine.system} is not finished, and can’t be started.`;
    const group = off.find(({ id }) => id === machine.group_id);
    return group ? `Network boot is off for ${group.name}.` : (machine.template?.wrong ?? "");
  }
  const installs = machines.some((machine) => machine.installs && !whyNever(machine));
  const whyNot = (machine: Machine): string =>
    whyNever(machine) || (installs && !machine.installs ? `${machine.system} only starts, and installs nothing.` : "");

  const asked = machines.filter((machine) => !whyNot(machine));
  return {
    installs,
    asked,
    boots: gathered(asked, ({ system, template }) => `${system}\n${template?.name}`).map(([, some]) => ({
      name: some[0]!.system,
      answers: some[0]!.template?.name,
      minutes: some[0]!.usual_minutes,
      machines: some,
    })),
    left: gathered(machines.filter(whyNot), whyNot).map(([why, some]) => ({ why, machines: some })),
  };
}

// gathered is machines by what is the same of some of them, the most first.
const gathered = (machines: Machine[], by: (machine: Machine) => string): [string, Machine[]][] =>
  [...Map.groupBy(machines, by)].sort(([, a], [, b]) => b.length - a.length);

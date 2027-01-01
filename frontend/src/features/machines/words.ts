// SPDX-License-Identifier: Apache-2.0

import type { BootEntry, ItsFile, Machine, Named } from "@/api/types";
import type { Card, GroupOfThem, MachineInFull, Stranger, Told } from "@/features/machines/api";
import { isInstalling, lacking, lastHeard, storyOf, type Story } from "@/utils/machines";
import { ago, began, briefly } from "@/utils/time";
import { count, inWords, some } from "@/utils/words";

type ItsGroup = Pick<GroupOfThem, "name" | "paused"> | null;

// offFor says of a group that it has network boot switched off, if it has.
export const offFor = (group: ItsGroup): string => (group?.paused ? `Network boot is off for ${group.name}.` : "");

// storyIn is how a machine is doing, in its group. That may have network boot switched off, and then there is nothing that
// the machine could be asked to do.
export function storyIn(machine: Machine, group: ItsGroup, now: Date): Story {
  const story = storyOf(machine, now, group);
  const off = offFor(group);
  if (!off) return story;
  if (isInstalling(machine)) return { ...story, deed: undefined };
  if (machine.state === "nothing") return story;
  if (machine.state === "own_disk")
    return { line: story.line, said: `${off} Until it is switched on, Netboot sends it to its own disk.` };
  return { ...story, said: `${story.said} ${off}`, deed: undefined };
}

// neverAsked is said of a machine that waits to boot, was sent its bootloader and never asked for more, which any other
// does within seconds. Its firmware may have refused to start that, and nothing else would tell.
export function neverAsked({ state, bootloader_at, last_boot_at }: MachineInFull, now: Date): string {
  if (state !== "ready" || !bootloader_at) return "";
  const sent = new Date(bootloader_at);
  if (now.getTime() - sent.getTime() < 60_000 || (last_boot_at && new Date(last_boot_at) > sent)) return "";
  const why = "with Secure Boot on, its firmware has to allow what Microsoft signs for third parties.";
  return `It was sent its bootloader ${ago(sent, now, true)}, and never asked what to boot. Its screen may say why: ${why}`;
}

// inShort is how it is doing in one sentence, for a page that says beneath what went wrong.
export function inShort(machine: MachineInFull, group: ItsGroup, now: Date): string {
  const at = machine.at ? new Date(machine.at) : now;
  const never = !group?.paused && neverAsked(machine, now);
  if (never) return never;
  if (machine.state === "stopped") return `It stopped ${ago(at, now, true)}, and boots from its own disk.`;
  if (machine.state === "silent")
    return `${lastHeard(machine)} ${began(at, now)}, and ${storyIn(machine, group, now).trouble!.what}.`;
  if (machine.state === "cannot_boot" && machine.reason)
    return `Until it has another answer file, it goes to its own disk. ${offFor(group)}`.trim();
  return storyIn(machine, group, now).said;
}

// nextOf is what a machine does the next time that it boots. One that asks in the middle of an install is sent to its own
// disk. It is not in the middle of one until it has fetched its answer file: nothing is on its disk before that.
export function nextOf({ state, install, group, boot_entry, template }: MachineInFull): "system" | "own_disk" {
  const begins = state === "ready" || (state === "silent" && !install?.answered_at);
  const can = boot_entry && !boot_entry.lacks.length && !template?.wrong;
  return begins && !group?.paused && can ? "system" : "own_disk";
}

// nowBoots is said once a machine that had nothing to boot was given something.
export function nowBoots({
  name,
  system,
  installs,
  group,
  state,
  lacks,
  reason,
}: MachineInFull): [words: string, more: string] {
  if (state === "ready")
    return [
      `${name} ${installs ? "installs" : "starts"} ${system} at its next boot.`,
      "Restart it from the network, and it begins.",
    ];
  const why = group?.paused ? `Network boot is off for ${group.name}.` : reason || `${system} ${lacking(lacks)}.`;
  return [`${name} is set to boot ${system}.`, why];
}

// howLong is how long an install goes on still. Where nobody can say, it is how long it has gone on.
export function howLong(machine: Machine, now: Date): { minutes: string; word: string; more?: string } {
  const { minutes_left, last_install } = machine;
  const usual = usualOf(machine);
  const more = usual ? `${last_install} usually takes ${usual} here.` : undefined;
  if (minutes_left) return { minutes: `${minutes_left} min`, word: "left", more };
  const gone = Math.floor((now.getTime() - new Date(machine.at!).getTime()) / 60_000);
  return {
    minutes: `${Math.max(gone, 1)} min`,
    word: "so far",
    more: more ?? "None of this has ended here yet, so nobody can say how long it takes.",
  };
}

// usualOf is how long what a machine installs takes here, if that is known: it may be set to boot something else by now.
export const usualOf = ({ last_install, system, usual_minutes }: Machine): string =>
  usual_minutes && last_install === system ? count(usual_minutes, "minute") : "";

// adviceOn is what to do about a machine that stopped, and what its settings are good for then, if anything.
export function adviceOn(reason: string): { says: string; settings: string } {
  if (/\bSecure Boot\b/.test(reason))
    return {
      says: "Nobody that it trusts has signed that. Turn Secure Boot off in its firmware, or choose something else.",
      settings: "Choose something else",
    };
  const none = /\bno\b[^.]*\bdisk\b/i.test(reason);
  return {
    says: none ? "Look at its disk controller, or name the disk to use in its settings, and install again." : "",
    settings: /\bdisks?\b/i.test(reason) ? "Name a disk" : "",
  };
}

// othersOf says of the rest of its group that nothing went wrong there, where that is so.
export function othersOf(group: MachineInFull["group"]): string {
  if (!group?.others || group.others !== group.others_installed) return "";
  return `The other ${inWords(group.others)} in ${group.name} installed fine.`;
}

// ---- what it is, and what it is told

// cardIn is an interface in a line, after its address. Without one it is called by its name.
export function cardIn({ name, mac, address, vlan, ipv6_address, network }: Card, primary?: Card["network"]): string {
  const parts = [
    address ? name : "",
    mac || "no MAC yet",
    vlan ? `VLAN ${vlan}` : "",
    ipv6_address,
    network && network.id !== primary?.id ? `on ${network.name}` : "",
    address ? "" : "takes whatever address it is given",
  ];
  return parts.filter(Boolean).join(", ");
}

// WHO is who can say something of a machine. The last that does has the last word.
export const WHO: Record<Told["from"], string> = {
  server: "this server",
  boot_entry: "its boot entry",
  group: "its group",
  machine: "this machine",
};

// valueOf is what an answer file is told, in as little room as there is for it.
export function valueOf({ name, value, hidden }: Told): string {
  if (hidden) return "Not shown";
  const lines = value.trim().split("\n");
  if (lines.length === 1) return value;
  return count(lines.length, name.endsWith("_keys") ? "key" : "line");
}

// askedToBoot is how often a machine that nobody has added wanted to boot, and since when.
export function askedToBoot(stranger: Stranger, now: Date): string {
  const { times, first_at } = stranger;
  const last = fromWhere(stranger, now);
  if (times === 1) return `Asked once, ${last}`;
  return `Asked ${count(times, "time")} since ${briefly(new Date(first_at), now)}, last ${last}`;
}
// lastAsked is the same in short.
export const lastAsked = (stranger: Stranger, now: Date): string => `Asked ${fromWhere(stranger, now)}`;

function fromWhere({ last_at, address }: Stranger, now: Date): string {
  const last = ago(new Date(last_at), now);
  return address ? `${last}, from ${address}` : last;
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

// asAbove is the choice to name no answer file for a machine by itself, by the one that it gets then.
export function asAbove(above: ItsFile | null, entry: BootEntry | undefined): string {
  if (above) return `As its ${above.from === "group" ? "group" : "boot entry"} says: ${above.name}`;
  return !entry || entry.reads === null ? "None" : "None: it stops and asks";
}

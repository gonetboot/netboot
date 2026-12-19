// SPDX-License-Identifier: Apache-2.0

import type { AnswerFile, BootEntry } from "@/api/types";
import type { State } from "@/content/states";
import type {
  Added,
  Card,
  CardRequest,
  Fleet,
  GroupOfThem,
  MachineInFull,
  MachineRequest,
} from "@/features/machines/api";
import { answersOf } from "@/utils/answers";
import { lacking } from "@/utils/machines";
import { capital, count, listed, some } from "@/utils/words";

// Beginning is what comes of new machines, by what there is for them to boot. The server decides it in the same way.
export interface Beginning {
  picture: { state: State; icon: string; percent: number };
  installs: boolean; // by itself, and does not only start
  says: string;
}

export function beginningOf(
  entry: BootEntry | undefined,
  group: GroupOfThem | undefined,
  { n = 1, own }: { n?: number; own?: AnswerFile } = {}, // how many they are, and the answer file that is named for them
): Beginning {
  const one = n === 1;
  const file = answersOf(entry, { own, group });
  const begins = (state: State, says: string): Beginning => ({
    picture: { state, icon: entry?.icon ?? "", percent: 0 },
    installs: !!file,
    says,
  });
  if (!entry) return begins("nothing", one ? "Nothing to boot yet." : "They have nothing to boot yet.");

  const does = file ? "install" : "start";
  if (group?.paused) {
    const why = `network boot is off for ${group.name}`;
    return begins("own_disk", `${one ? "It is" : "They are"} not asked to ${does}, as ${why}.`);
  }
  const cannot = entry.lacks.length ? `${entry.name} ${lacking(entry.lacks)}.` : file?.wrong;
  if (cannot) return begins("cannot_boot", `${one ? "It" : "They"} can’t boot: ${cannot}`);
  return begins("ready", one ? `${capital(does)}s at its next boot.` : `They ${does} at their next boot.`);
}

// bootsWhat is what the machines of a group boot, in a sentence.
export function bootsWhat(group: GroupOfThem | undefined): string {
  if (!group) return "A group says what they boot.";
  return group.boot_entry ? `It boots ${group.boot_entry.name}.` : "Each of its machines decides for itself.";
}

// wereAdded is said once machines are there, with the addresses that they were given, if they were to have some (given).
export function wereAdded(
  added: Added[],
  begins: Beginning,
  group: GroupOfThem | undefined,
  given: boolean,
): [words: string, more: string] {
  const one = added.length === 1;
  const names = added.map(({ name }) => name);
  const they = added.length === 2 ? "Both" : "All";
  const waits = one
    ? `It ${group ? `is in ${group.name}, waiting` : "waits"} for its next boot.`
    : `${they} ${group ? `are in ${group.name}, waiting` : "wait"} for their next boot.`;
  const more = [
    given && `${one ? "It has" : "They have"} ${some(added.map(({ address }) => address))}.`,
    begins.picture.state === "ready" ? waits : begins.says,
  ];
  const who = names.length > 2 ? count(names.length, "machine") : listed(names);
  return [`${who} ${one ? "is" : "are"} added.`, more.filter(Boolean).join(" ")];
}

// nextName is the next name in a row that no machine has, such as web07 after web01.
export function nextName(name: string, { items }: Fleet): string {
  const taken = new Set(items.map((one) => one.name.toLowerCase()));
  const [, stem = "", digits = ""] = /^(.*?)(\d{0,9})$/.exec(name)!;
  const nth = (n: number): string => (digits ? stem + String(n).padStart(digits.length, "0") : `${name}-${n}`);
  let n = digits ? Number(digits) : 2;
  while (taken.has(nth(n).toLowerCase())) n++;
  return nth(n);
}

// ---- a machine like another one

// One that somebody names is fixed, as it is for any new machine. One that is looked for is what theirs is, and fixed where
// DHCP gives them any.
const isFixed = ({ address, fixed }: Card, own: CardRequest): boolean =>
  !!own.address || (!!own.next_free_on && (fixed || !address));

const nextAfter = ({ network, address }: Card): CardRequest =>
  network ? { next_free_on: network.id, next_free_after: address } : {};

// copyOf is all that a machine has but its names, its MACs and its addresses, of which no two can have the same. The copy
// boots over an interface with this MAC and address (its), and the others get the next address that is free after theirs.
export function copyOf(machine: MachineInFull, its: CardRequest): MachineRequest {
  const { comment, stage, cmdline, variables, interfaces } = machine;
  return {
    comment,
    stage,
    cmdline,
    variables,
    interfaces: interfaces.map((card) => {
      const { name, gateway, mtu, vlan, primary } = card;
      const own = primary ? its : nextAfter(card);
      return { name, gateway, mtu, vlan, primary, ...own, fixed: isFixed(card, own) };
    }),
  };
}

// stillToSay is what a copy has not, and only somebody who stands before the machine knows.
export function stillToSay({ interfaces }: MachineInFull): string {
  const names = interfaces.filter(({ mac, primary }) => mac && !primary).map(({ name }) => name);
  if (!names.length) return "";
  return `${listed(names)} still ${names.length === 1 ? "needs its MAC" : "need their MACs"}.`;
}

// ---- what the server would not take

type Wrong = Readonly<Record<string, string>>;

// saidAbove is what a window says over its fields, once something was refused: why, where none of them says it (here).
export function saidAbove(error: string, wrong: Wrong, here: (place: string) => boolean): string {
  const elsewhere = Object.entries(wrong).find(([place]) => !here(place));
  if (elsewhere) return elsewhere[1];
  return Object.keys(wrong).length ? "" : error;
}

// wrongOfAll is why something was refused that several machines are given together, such as their group.
export const wrongOfAll = (wrong: Wrong, field: string): string | undefined =>
  Object.entries(wrong).find(([place]) => place.endsWith(`.${field}`))?.[1];

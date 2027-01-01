// SPDX-License-Identifier: Apache-2.0

import { computed, type ComputedRef } from "vue";

import type { Machine } from "@/api/types";
import type { State } from "@/content/states";
import type { Fleet, GroupOfThem, Listed } from "@/features/machines/api";

// ---- which of them are shown

export type Part = "installing" | "need" | "next" | "installed";

export const PARTS: Record<Part, State[]> = {
  installing: ["installing", "booting"],
  need: ["stopped", "silent", "cannot_boot"],
  next: ["ready"],
  installed: ["installed"],
};
export const isPart = (word: string): word is Part => word in PARTS;

export const partOf = (machines: Listed[], part?: Part): Listed[] =>
  part ? machines.filter(({ state }) => PARTS[part].includes(state)) : machines;

// ---- in which order

// From so many on not all are shown at once, so that a page stays quick.
export const LARGE = 200;

// Who needs somebody comes first, then what goes on now, and then what is to come.
const FIRST = [PARTS.need, PARTS.installing, PARTS.next];
function rank({ state }: Machine): number {
  const at = FIRST.findIndex((states) => states.includes(state));
  return at < 0 ? FIRST.length : at;
}
export const needFirst = (machines: Listed[]): Listed[] => machines.toSorted((a, b) => rank(a) - rank(b));

// Together is a group with those of its machines that are shown, or the machines that are in none.
export interface Together {
  id: number; // 0 for those in no group
  group: GroupOfThem | null;
  machines: Listed[];
}

// together puts machines into their groups: those first with one that needs somebody, then the largest. Those that are in
// none are the last then, however many they are.
export function together(machines: Listed[], groups: Fleet["groups"]): Together[] {
  const of = Map.groupBy(machines, ({ group_id }) => group_id);
  const all: Together[] = [...groups, null].map((group) => ({
    id: group?.id ?? 0,
    group,
    machines: of.get(group?.id ?? null) ?? [],
  }));
  const needs = (one: Together): number => Number(one.machines.some(({ state }) => PARTS.need.includes(state)));
  return all
    .filter((one) => one.machines.length)
    .toSorted(
      (a, b) => needs(b) - needs(a) || Number(!!b.group) - Number(!!a.group) || b.machines.length - a.machines.length,
    );
}

// steady is things in the order that they were in, for as long as none has come that was not there before: a machine whose
// state changes must not run away from under somebody's finger.
export const steady = <T extends { id: number }>(sorted: () => T[]): ComputedRef<T[]> =>
  computed((before?: T[]) => {
    const now = sorted();
    const places = new Map(before?.map(({ id }, i) => [id, i]));
    if (!now.every(({ id }) => places.has(id))) return now;
    return now.toSorted((a, b) => places.get(a.id)! - places.get(b.id)!);
  });

// ---- how wide

const FEW = 4;

// widthsOf gives groups with a few machines a row together, and the one with more of them more of it. All others have one
// for themselves. It is in twelfths.
export function widthsOf(sizes: number[]): number[] {
  const widths: number[] = [];
  while (widths.length < sizes.length) {
    const [a, b] = sizes.slice(widths.length);
    if (b === undefined || Math.max(a!, b) > FEW) widths.push(12);
    else if (a === b) widths.push(6, 6);
    else widths.push(...(a! > b ? [7, 5] : [5, 7]));
  }
  return widths;
}

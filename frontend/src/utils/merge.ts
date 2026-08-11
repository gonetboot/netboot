// SPDX-License-Identifier: Apache-2.0

import { same } from "@/utils/same";

// Merge puts together what two people made of the same thing (was) at the same time: what is written here, and what somebody
// else has saved meanwhile (now). What was changed here stays as it is written, and what was left alone is as it is saved.
export type Merge<T> = (was: T, written: T, now: T) => T;

// mergeWhole is for what is one thing, such as a name or a number.
export const mergeWhole = <T>(was: T, written: T, now: T): T => (same(written, was) ? now : written);

// Entry is one of several things that are told apart by their names.
export type Entry<T> = [name: string, thing: T];

// mergeEntries is for several things, each by itself (each). What somebody else has added or taken away comes or goes here
// too, unless something was made of it here.
export function mergeEntries<T>(
  was: Entry<T>[],
  written: Entry<T>[],
  now: Entry<T>[],
  each: Merge<T> = mergeWhole,
): Entry<T>[] {
  if (same(written, was)) return now;
  const before = new Map(was);
  const here = new Map(written);
  const there = new Map(now);
  const kept = written.flatMap(([name, thing]): Entry<T>[] => {
    if (!before.has(name)) return [[name, thing]];
    const had = before.get(name)!;
    if (there.has(name)) return [[name, each(had, thing, there.get(name)!)]];
    return same(thing, had) ? [] : [[name, thing]];
  });
  return [...kept, ...now.filter(([name]) => !before.has(name) && !here.has(name))];
}

// mergeLines is for a text that has one thing to a line. Its empty lines stay for as long as only one of them has changed it.
export const mergeLines: Merge<string> = (was, written, now) =>
  written === was || now === was
    ? mergeWhole(was, written, now)
    : mergeEntries(linesOf(was), linesOf(written), linesOf(now))
        .map(([line]) => line)
        .join("\n");
const linesOf = (text: string): Entry<string>[] =>
  text
    .split("\n")
    .filter(Boolean)
    .map((line) => [line, line]);

// mergeField is for whatever else a field holds. Names and what each is, such as variables, are several things.
export function mergeField<T>(was: T, written: T, now: T): T {
  if (!isNames(was) || !isNames(written) || !isNames(now)) return mergeWhole(was, written, now);
  return Object.fromEntries(mergeEntries(Object.entries(was), Object.entries(written), Object.entries(now))) as T;
}
const isNames = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

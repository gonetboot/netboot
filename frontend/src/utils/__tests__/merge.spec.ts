// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { mergeEntries, mergeField, mergeLines, type Entry } from "@/utils/merge";

describe("what two people made of the same thing", () => {
  it.each<[string, unknown, unknown, unknown, unknown]>([
    ["follows what is saved where nobody changed it here", "web", "web", "db", "db"],
    ["stays as it is written here", "web", "web-01", "web", "web-01"],
    ["stays as it is written here, also where both changed it", "web", "web-01", "db", "web-01"],
    ["is a list as a whole", ["/a", "/b"], ["/a", "/c"], ["/a", "/b", "/d"], ["/a", "/c"]],
    ["is a range that is switched on here", null, { from: "1", to: "2" }, null, { from: "1", to: "2" }],
    ["is a range that is switched off here", { from: "1", to: "2" }, null, { from: "1", to: "3" }, null],
  ])("%s", (_, was, written, now, merged) => {
    expect(mergeField(was, written, now)).toEqual(merged);
  });

  const WAS = { disk: "/dev/sda", filesystem: "ext4", packages: "htop" };
  it.each<[string, Record<string, string>, Record<string, string>, Record<string, string>]>([
    ["are as they are saved where nobody changed one here", WAS, { disk: "/dev/sdb" }, { disk: "/dev/sdb" }],
    [
      "have what was changed here and what was changed there",
      { ...WAS, packages: "htop vim" },
      { ...WAS, disk: "/dev/sdb" },
      { disk: "/dev/sdb", filesystem: "ext4", packages: "htop vim" },
    ],
    [
      "have what was added here and what was added there",
      { ...WAS, timezone: "UTC" },
      { ...WAS, locale: "de_DE.UTF-8" },
      { ...WAS, timezone: "UTC", locale: "de_DE.UTF-8" },
    ],
    [
      "do not have what was taken away here, or there",
      { disk: "/dev/sda", packages: "htop" },
      { filesystem: "ext4", packages: "htop" },
      { packages: "htop" },
    ],
    [
      "have what was changed here, though it was taken away there",
      { ...WAS, disk: "/dev/sdb" },
      { filesystem: "ext4", packages: "htop" },
      { ...WAS, disk: "/dev/sdb" },
    ],
    [
      "do not have what was taken away here, though it was changed there",
      { filesystem: "ext4", packages: "htop" },
      { ...WAS, disk: "/dev/sdb" },
      { filesystem: "ext4", packages: "htop" },
    ],
    [
      "are as they are written here where both have changed or added the same one",
      { ...WAS, disk: "/dev/sdb", timezone: "UTC" },
      { ...WAS, disk: "/dev/sdc", timezone: "Europe/Berlin" },
      { ...WAS, disk: "/dev/sdb", timezone: "UTC" },
    ],
  ])("with several names in it %s", (_, written, now, merged) => {
    expect(mergeField(WAS, written, now)).toEqual(merged);
  });
});

it("several things stay in the order they are in here, and what is new comes after them", () => {
  const one = (name: string, thing = "as it was"): Entry<string> => [name, thing];
  const was = [one("a"), one("b"), one("c")];
  const here = [one("c", "changed"), one("mine"), one("a"), one("b")];
  const now = [one("theirs"), one("b", "changed there"), one("a"), one("c")];
  expect(mergeEntries(was, here, now)).toEqual([
    one("c", "changed"),
    one("mine"),
    one("a"),
    one("b", "changed there"),
    one("theirs"),
  ]);
});

it("each of several things can be put together in a way of its own", () => {
  const add = (was: number, written: number, now: number): number => written + now - was;
  expect(mergeEntries([["a", 1]], [["a", 3]], [["a", 5]], add)).toEqual([["a", 7]]);
});

describe("a text with one thing to a line", () => {
  it.each([
    ["loses the line that was taken away there, and has the one that was added here", "a\nb\nc", "b", "b\nc"],
    ["has what was added on both sides, once", "a\nb\nc", "a\nb\nc\nd", "a\nb\nc\nd"],
    ["stays as it is being written while nobody else changes it", "a\n\nb\n", "a\nb", "a\n\nb\n"],
    ["is as it is saved where nobody changed it here", "a\nb", "a\n\nc\n", "a\n\nc\n"],
    ["is empty once everything was taken away", "", "a\nb", ""],
  ])("%s", (_, written, now, merged) => {
    expect(mergeLines("a\nb", written, now)).toBe(merged);
  });
});

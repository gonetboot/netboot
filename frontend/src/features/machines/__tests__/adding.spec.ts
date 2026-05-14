// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { card, DEBIAN, FLEET, inFull, machine, WEB, WEB01 } from "@/features/machines/__tests__/fleet";
import { nextName, stillToSay, wereAdded, beginningOf } from "@/features/machines/adding";
import type { Fleet } from "@/features/machines/api";

const having = (...names: string[]): Fleet => ({
  ...FLEET,
  items: names.map((name) => machine(name, null, null, "nothing")),
});

describe("the name of the next machine", () => {
  it.each([
    ["web01", ["web01", "web02", "web04"], "web03"],
    ["web01", ["web01", "WEB02"], "web03"],
    ["web09", ["web09"], "web10"],
    ["node-099", ["node-099", "node-100"], "node-101"],
    ["kiosk-lobby", ["kiosk-lobby", "kiosk-lobby-2"], "kiosk-lobby-3"],
    ["7", ["7"], "8"],
    ["web01", [], "web01"],
  ])("goes on from %s, where there are %j", (name, taken, next) => {
    expect(nextName(name, having(...taken))).toBe(next);
  });
});

describe("what a copy still needs", () => {
  const has = (...names: string[]): string =>
    stillToSay(inFull(WEB01, { interfaces: names.map((name, i) => card({ name, primary: !i })) }));

  it("is the MACs of its other interfaces, which nobody knows who does not stand before it", () => {
    expect([has("eno1"), has("eno1", "eno2"), has("eno1", "eno2", "eno3")]).toEqual([
      "",
      "eno2 still needs its MAC.",
      "eno2 and eno3 still need their MACs.",
    ]);
    const without = inFull(WEB01, { interfaces: [card(), card({ name: "bond0", mac: "", primary: false })] });
    expect(stillToSay(without), "the machine has none for that one either").toBe("");
  });
});

describe("what is said once machines are added", () => {
  const some = (n: number): Parameters<typeof wereAdded>[0] =>
    Array.from({ length: n }, (_, i) => ({ id: i + 1, name: `node${i + 1}`, mac: "", address: `10.20.0.${i + 1}` }));

  it("names one or two of them, and counts more", () => {
    const say = (n: number, given: boolean, group?: typeof WEB): [string, string] =>
      wereAdded(some(n), beginningOf(DEBIAN, group, n), group, given);
    expect(say(1, false)).toEqual(["node1 is added.", "It waits for its next boot."]);
    expect(say(2, true)).toEqual([
      "node1 and node2 are added.",
      "They have 10.20.0.1 and 10.20.0.2. Both wait for their next boot.",
    ]);
    expect(say(12, false, WEB)).toEqual([
      "12 machines are added.",
      "All are in Web servers, waiting for their next boot.",
    ]);
  });
});

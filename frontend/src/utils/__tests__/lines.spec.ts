// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { changedLines } from "@/utils/lines";

const text = (...lines: string[]): string => lines.join("\n");

describe("the lines that somebody has changed", () => {
  const before = text("one", "two", "three", "four", "five");

  it("are none in a text that is as it was", () => {
    expect(changedLines(before, before)).toEqual({ count: 0, lines: [] });
  });

  it("are where something is new, different or gone", () => {
    expect(changedLines(before, text("one", "two", "new", "three", "four", "five"))).toEqual({ count: 1, lines: [3] });
    expect(changedLines(before, text("one", "2", "three", "four", "five"))).toEqual({ count: 1, lines: [2] });
    expect(changedLines(before, text("one", "five")), "of which none is left to see").toEqual({ count: 3, lines: [] });
    expect(changedLines(before, `${before}\n`), "the end of the last line too").toEqual({ count: 1, lines: [6] });
  });

  it("are told apart in several places", () => {
    expect(changedLines(before, text("1", "two", "new", "newer", "three", "five", "six"))).toEqual({
      count: 5,
      lines: [1, 3, 4, 7],
    });
  });

  it("count once where a line is in place of another, and all where more go than come", () => {
    expect(changedLines(before, text("one", "2", "five"))).toEqual({ count: 3, lines: [2] });
    expect(changedLines("", text("a", "b"))).toEqual({ count: 2, lines: [1, 2] });
    expect(changedLines(text("a", "b"), "")).toEqual({ count: 2, lines: [1] });
  });

  it.each([
    ["a # # # b c", "a new # # b d", [2, 6]],
    ["# # # # # a", "new # # # # b", [1, 6]],
    ["a # # # # #", "b # # # # new", [1, 6]],
    ["a # # b # # c", "a # new b new # c", [3, 5]],
  ])("are the ones that somebody wrote in, also where several are alike: from %s to %s", (old, now, lines) => {
    expect(changedLines(old.replaceAll(" ", "\n"), now.replaceAll(" ", "\n"))).toEqual({ count: 2, lines });
  });

  it("are told apart in a long text too, unless much of it is another", () => {
    const long = Array.from({ length: 10_000 }, (_, i) => `line ${i % 7}`);
    const ends = ["first", ...long.slice(1, -1), "last"];
    expect(changedLines(text(...long), text(...ends))).toEqual({ count: 2, lines: [1, 10_000] });
    const other = long.map((line, i) => (i % 2 ? line : "other"));
    expect(changedLines(text(...long), text(...other)).count, "all between the first and the last").toBe(9_999);
  });

  it("are as few as they can be", () => {
    let seed = 1;
    const next = (below: number): number => (seed = (seed * 48_271) % 2_147_483_647) % below;
    const some = (): string[] => Array.from({ length: 1 + next(12) }, () => "abc"[next(3)]!);
    // How many lines two texts have in common at most, worked out the slow way.
    const common = ([a, ...as]: string[], [b, ...bs]: string[]): number => {
      if (a === undefined || b === undefined) return 0;
      return a === b ? 1 + common(as, bs) : Math.max(common(as, [b, ...bs]), common([a, ...as], bs));
    };
    for (let i = 0; i < 200; i++) {
      const [old, now] = [some(), some()];
      const { lines } = changedLines(text(...old), text(...now));
      const kept = now.filter((_, at) => !lines.includes(at + 1));
      expect([kept.length, common(old, kept)], `${old.join("")} to ${now.join("")}`).toEqual([
        common(old, now),
        kept.length,
      ]);
    }
  });
});

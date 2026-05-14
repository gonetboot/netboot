// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { macOf, wrongMAC } from "@/features/machines/macs";

describe("a MAC", () => {
  it("is the same in whichever way it is written", () => {
    const ways = ["52:54:00:4a:10:0b", " 52-54-00-4A-10-0B ", "5254.004a.100b", "5254004A100B"];
    expect(ways.map(macOf)).toEqual(ways.map(() => "52:54:00:4a:10:0b"));
    expect(ways.map(wrongMAC)).toEqual(["", "", "", ""]);
  });

  it("is not guessed at where it is none", () => {
    const none = ["", "52:54:00:4a:10", "52:54-00:4a:10:0b", "52:54:00:4a:10:0g", "5254.004a.100", "web01"];
    expect(none.map(macOf)).toEqual(none.map(() => ""));
  });

  it("has what is wrong with it said as the server does", () => {
    const pairs = "A MAC is six pairs of digits and letters from a to f, such as 52:54:00:4a:10:0b.";
    expect(
      ["", " ", "52:54:00:4a:10:", "52-54-00-4a-10-0b-11", "52:54:00:4a:10:0g", "52", "web01"].map(wrongMAC),
    ).toEqual([
      "",
      "",
      "A MAC has six parts, and this has five.",
      "A MAC has six parts, and this has seven.",
      pairs,
      pairs,
      pairs,
    ]);
  });
});

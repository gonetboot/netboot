// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { capital, count, inWords, listed, sentence, some } from "@/utils/words";

describe("words", () => {
  it("say how many there are of something", () => {
    expect([0, 1, 24, 12_000].map((n) => count(n, "machine"))).toEqual([
      "0 machines",
      "1 machine",
      "24 machines",
      "12,000 machines",
    ]);
    expect(count(2, "boot entry", "boot entries")).toBe("2 boot entries");
  });

  it("say a small number in words, and any other in figures", () => {
    expect([1, 4, 10, 11, 1200].map(inWords)).toEqual(["one", "four", "ten", "11", "1,200"]);
  });

  it("are put one after another as in a sentence", () => {
    expect([[], ["a phone"], ["a phone", "a tablet"], ["a phone", "a tablet", "2 computers"]].map(listed)).toEqual([
      "",
      "a phone",
      "a phone and a tablet",
      "a phone, a tablet and 2 computers",
    ]);
  });

  it("name a few of many", () => {
    const web = (n: number): string[] => Array.from({ length: n }, (_, i) => `web${i + 1}`);
    expect([1, 4, 5, 1203].map((n) => some(web(n)))).toEqual([
      "web1",
      "web1, web2, web3 and web4",
      "web1, web2, web3 and 2 more",
      "web1, web2, web3 and 1,200 more",
    ]);
    expect(
      [0, 1, 4, 5, 1203].map((all) => some(web(Math.min(all, 4)), all)),
      "of those counted elsewhere",
    ).toEqual([
      "",
      "web1",
      "web1, web2, web3 and web4",
      "web1, web2, web3 and 2 more",
      "web1, web2, web3 and 1,200 more",
    ]);
  });

  it("begin with a capital letter where they stand by themselves", () => {
    expect([capital("yesterday"), capital("4 min ago"), capital("")]).toEqual(["Yesterday", "4 min ago", ""]);
  });

  it("end with a full stop, which is not said twice", () => {
    expect(["Racks 1 to 4", "Not used yet.", "Whose is this?"].map(sentence)).toEqual([
      "Racks 1 to 4.",
      "Not used yet.",
      "Whose is this?",
    ]);
  });
});

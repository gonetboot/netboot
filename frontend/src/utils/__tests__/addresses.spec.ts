// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import {
  addressOf,
  between,
  blockOf,
  endOf,
  fromTo,
  holds,
  lastOf,
  listensAt,
  numberOf,
  split,
} from "@/utils/addresses";

describe("addresses", () => {
  it("are numbers that follow on one another", () => {
    expect([numberOf("0.0.0.0"), numberOf("10.20.0.1"), numberOf(" 255.255.255.255 ")]).toEqual([
      0, 169082881, 4294967295,
    ]);
    expect([0, 169082881, 4294967295].map(addressOf)).toEqual(["0.0.0.0", "10.20.0.1", "255.255.255.255"]);
    expect(addressOf(numberOf("10.20.0.255") + 1)).toBe("10.20.1.0");
  });

  it.each(["", "10.20.0", "10.20.0.256", "10.20.0.1.1", "10.20.0.x", "::1"])(
    "are not what is written as %j",
    (words) => {
      expect(numberOf(words)).toBeNaN();
    },
  );
});

describe("the addresses of a network", () => {
  it("are all that begin as it does", () => {
    expect(blockOf("10.20.0.0/24")).toEqual({ first: numberOf("10.20.0.0"), size: 256 });
    expect(blockOf(" 10.20.0.77/24 "), "whichever of them is written").toEqual(blockOf("10.20.0.0/24"));
    expect(fromTo(blockOf("10.20.0.0/22")!)).toBe("10.20.0.0 to 10.20.3.255");
    expect([blockOf("10.0.0.0/8")?.size, blockOf("10.20.0.4/30")?.size]).toEqual([2 ** 24, 4]);
  });

  it.each(["", "10.20.0.0", "10.20.0.0/", "10.20.0.0/x", "10.20.0/24", "10.0.0.0/7", "10.20.0.0/31", "fd00::/64"])(
    "are none where it is written as %j",
    (words) => expect(blockOf(words)).toBeUndefined(),
  );

  it("can be a part of it, from one to another", () => {
    const part = between("10.20.0.150", "10.20.0.199")!;
    expect([part.size, addressOf(lastOf(part))]).toEqual([50, "10.20.0.199"]);
    expect(
      ["10.20.0.149", "10.20.0.150", "10.20.0.199", "10.20.0.200", ""].map((one) => holds(part, numberOf(one))),
    ).toEqual([false, true, true, false, false]);
    expect(between("10.20.0.9", "10.20.0.9")?.size).toBe(1);
    expect([between("10.20.0.9", "10.20.0.8"), between("", "10.20.0.8"), between("10.20.0.9", "")]).toEqual([
      undefined,
      undefined,
      undefined,
    ]);
  });

  it.each([
    ["10.20.0.0/30", 4, 1],
    ["10.20.0.0/24", 256, 1],
    ["10.20.0.0/23", 32, 16],
    ["10.20.0.0/20", 256, 16],
    ["10.20.0.0/16", 256, 256],
    ["10.0.0.0/8", 256, 65536],
  ])("are never more than 256 squares: %s are %i of %i", (subnet, squares, size) => {
    const block = blockOf(subnet)!;
    const all = split(block);
    expect([all.length, all[0]?.size, all[0]?.first]).toEqual([squares, size, block.first]);
    expect(lastOf(all.at(-1)!), "they reach to its end").toBe(lastOf(block));
  });
});

describe("where something listens", () => {
  it.each(["67", ":67", "0.0.0.0:67", "[::]:67"])("is every address at %j", (place) => {
    expect(listensAt(place)).toEqual({ port: "67", only: "" });
  });

  it("can be one of them only", () => {
    expect(listensAt("10.20.0.5:67")).toEqual({ port: "67", only: "10.20.0.5" });
    expect(listensAt("[fd00::5]:69")).toEqual({ port: "69", only: "[fd00::5]" });
  });
});

describe("a MAC", () => {
  it("is told apart by its end", () => {
    expect(endOf("9c:6b:00:1e:42:a7")).toBe("1e:42:a7");
  });
});

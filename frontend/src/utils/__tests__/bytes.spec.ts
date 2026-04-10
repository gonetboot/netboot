// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { amount, amountOf } from "@/utils/bytes";

describe("bytes", () => {
  it("are said in the unit that suits them", () => {
    const said = [0, 512, 999, 1000, 1449, 9949, 9950, 84_000_000, 999_499_999, 999_500_000, 5_600_000_000];
    expect(said.map(amount)).toEqual([
      "0 bytes",
      "512 bytes",
      "999 bytes",
      "1 KB",
      "1.4 KB",
      "9.9 KB",
      "10 KB",
      "84 MB",
      "999 MB",
      "1 GB",
      "5.6 GB",
    ]);
    expect([1_400_000_000_000, 2_000_000_000_000_000].map(amount)).toEqual(["1.4 TB", "2000 TB"]);
  });

  it("are compared in the unit of the whole", () => {
    expect(amountOf(3_400_000_000, 5_600_000_000)).toBe("3.4 of 5.6 GB");
    expect(amountOf(700_000, 84_000_000)).toBe("1 of 84 MB");
    expect(amountOf(0, 5_600_000_000)).toBe("0 of 5.6 GB");
    expect(amountOf(4_000_000_000, 5_600_000_000)).toBe("4 of 5.6 GB");
  });
});

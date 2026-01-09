// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { clock, day, greeting } from "@/utils/time";

const at = (hour: number, minute = 0): Date => new Date(2000, 11, 23, hour, minute);

describe("times", () => {
  it("are said as people say them", () => {
    expect(["2:31\u00a0PM", "14:31"]).toContain(clock(at(14, 31))); // by the clock of whoever runs this
    expect(day(at(14))).toBe("Saturday, December 23");
  });

  it("greet by the time of day", () => {
    expect([4, 5, 11, 12, 17, 18, 23].map((hour) => greeting(at(hour)))).toEqual([
      "Good evening",
      "Good morning",
      "Good morning",
      "Good afternoon",
      "Good afternoon",
      "Good evening",
      "Good evening",
    ]);
  });
});

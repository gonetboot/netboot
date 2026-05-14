// SPDX-License-Identifier: Apache-2.0

import { expect, it } from "vitest";

import { numberIn } from "@/utils/numbers";

it("reads a number that somebody wrote, and has the server refuse what is none", () => {
  expect(["", "  ", "1500", " 9000 ", "0"].map(numberIn)).toEqual([0, 0, 1500, 9000, 0]);
  expect(["many", "-5", "1.5", "12345678901"].map(numberIn)).toEqual([-1, -1, -1, -1]);
});

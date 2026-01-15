// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { passphrase } from "@/utils/passphrase";

describe("a password that is made up", () => {
  it("is four words, long enough for the server, and another one each time", () => {
    const some = Array.from({ length: 200 }, passphrase);
    for (const one of some) expect(one).toMatch(/^[a-z]{4,9}(-[a-z]{4,9}){3}$/);
    expect(new Set(some).size).toBe(200);
  });
});

// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { next } from "@/utils/next";

describe("where to go after signing in", () => {
  it("is the page that was asked for", () => {
    expect(next("/machines/web01?tab=log#end")).toBe("/machines/web01?tab=log#end");
  });

  it("is the first page when none was, or more than one", () => {
    expect([undefined, null, "", ["/a", "/b"]].map(next)).toEqual(["/", "/", "/", "/"]);
  });

  it("is never on another site, however it is written", () => {
    const elsewhere = [
      "https://elsewhere.example",
      "//elsewhere.example",
      "/\\elsewhere.example",
      "/\t/elsewhere.example",
      "\\\\elsewhere.example",
      " //elsewhere.example",
      "/.//elsewhere.example",
      "javascript:alert(1)",
    ];
    for (const wanted of elsewhere) expect(next(wanted), JSON.stringify(wanted)).toBe("/");
  });

  it("is the first page when it is no address at all", () => {
    expect(["//", "///", "/\\", "//:80", "//a b", "//["].map(next)).toEqual(Array(6).fill("/"));
  });
});

// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { same } from "@/utils/same";
import { withValue, wrongWith } from "@/utils/values";

describe("names and what each is", () => {
  it("hold the same whichever of them comes first", () => {
    const disk = { disk: "/dev/sda", filesystem: "xfs" };
    expect(same(disk, { filesystem: "xfs", disk: "/dev/sda" })).toBe(true);
    expect(same({ told: disk }, { told: { filesystem: "xfs", disk: "/dev/sda" } }), "deeper down as well").toBe(true);
    expect(same(disk, { ...disk, filesystem: "ext4" })).toBe(false);
    expect(same(disk, { disk: "/dev/sda" })).toBe(false);
  });

  it("are not lists, where that is a difference", () => {
    expect([same(["a", "b"], ["a", "b"]), same(["a", "b"], ["b", "a"])]).toEqual([true, false]);
    expect([same(null, null), same("", null), same(1, 1)]).toEqual([true, false, true]);
  });

  it("have one of them set, and lose it where there is nothing to say", () => {
    const all = { filesystem: "xfs" };
    expect(withValue(all, "disk", "/dev/sda")).toEqual({ filesystem: "xfs", disk: "/dev/sda" });
    expect(withValue(all, "filesystem", "")).toEqual({});
    expect(all).toEqual({ filesystem: "xfs" });
  });

  it("say what is wrong with one of them at its own field", () => {
    const said = "disk is the name of a disk, such as /dev/sda.";
    expect(wrongWith("disk", said)).toBe("This is the name of a disk, such as /dev/sda.");
    expect([wrongWith("disk_type", said), wrongWith("dis", said), wrongWith("disk")]).toEqual(["", "", ""]);
  });
});

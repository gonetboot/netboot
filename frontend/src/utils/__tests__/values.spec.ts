// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { same } from "@/utils/same";
import { diskNames, mergeVariables, toRead, withValue, wrongWith, type Values } from "@/utils/values";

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

  it("name the disk by another variable for Windows", () => {
    expect([diskNames(), diskNames(true)]).toEqual([
      ["disk", "disk_type"],
      ["windows_disk", "disk_type"],
    ]);
  });

  it.each<[string, Values, Values, Values]>([
    [
      "is the one that was chosen here, whichever variable says it",
      { disk_type: "scsi", packages: "htop" },
      { disk: "/dev/sdb", packages: "htop vim" },
      { disk_type: "scsi", packages: "htop vim" },
    ],
    [
      "is the one that was named here, though it is another one there",
      { disk: "/dev/sda", packages: "htop" },
      { disk_type: "scsi", packages: "htop" },
      { disk: "/dev/sda", packages: "htop" },
    ],
    [
      "is as it is saved where nobody chose another one here",
      { disk_type: "nvme", packages: "vim" },
      { windows_disk: "1", packages: "htop" },
      { windows_disk: "1", packages: "vim" },
    ],
  ])("have one disk to install onto, which %s", (_, written, now, merged) => {
    expect(mergeVariables({ disk_type: "nvme", packages: "htop" }, written, now)).toEqual(merged);
  });

  it("are read by name, and of the secret ones there is only that", () => {
    expect(toRead({ timezone: "UTC", filesystem: "xfs" }, ["root_password"])).toEqual([
      ["filesystem", "xfs"],
      ["root_password", "Not shown"],
      ["timezone", "UTC"],
    ]);
  });

  it("say what is wrong with one of them at its own field", () => {
    const said = "disk is the name of a disk, such as /dev/sda.";
    expect(wrongWith("disk", said)).toBe("This is the name of a disk, such as /dev/sda.");
    expect([wrongWith("disk_type", said), wrongWith("dis", said), wrongWith("disk")]).toEqual(["", "", ""]);
  });
});

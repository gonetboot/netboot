// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import type { AnswerFile, BootEntry } from "@/api/types";
import type { Format } from "@/content/formats";
import { answersOf, pictureFor } from "@/utils/answers";

type Entry = Pick<BootEntry, "id" | "name" | "reads" | "template">;

const file = (id: number, name: string, format: Format = "preseed"): AnswerFile => ({ id, name, format });
const USUAL = file(1, "debian-preseed");
const WEBS = file(2, "web-preseed");
const OWN = file(3, "web01-preseed");
const KICKSTART = file(4, "rhel-kickstart", "kickstart");

const DEBIAN: Entry = { id: 1, name: "Debian 13", reads: "preseed", template: USUAL };
const ROCKY: Entry = { id: 2, name: "Rocky Linux 10", reads: "kickstart", template: KICKSTART };
const MEMTEST: Entry = { id: 3, name: "Memtest86+", reads: null, template: null };
const BARE: Entry = { id: 4, name: "Debian 12", reads: "preseed", template: null };
const UNKNOWN: Entry = { id: 5, name: "Proxmox VE", reads: "", template: null };

// What a group has for its machines beside what they boot.
const group = (entry: Entry | null, template: AnswerFile | null) => ({ boot_entry: entry, template });
const gets = (...of: Parameters<typeof answersOf>): string => {
  const its = answersOf(...of);
  return its ? `${its.name} from ${its.from}` : "none";
};

describe("the answer file of a machine", () => {
  it("is the one that is chosen nearest to it", () => {
    expect(gets(DEBIAN)).toBe("debian-preseed from boot_entry");
    expect(gets(DEBIAN, { group: group(DEBIAN, null) })).toBe("debian-preseed from boot_entry");
    expect(gets(DEBIAN, { group: group(DEBIAN, WEBS) })).toBe("web-preseed from group");
    expect(gets(DEBIAN, { group: group(DEBIAN, WEBS), own: OWN })).toBe("web01-preseed from machine");
    expect(gets(BARE)).toBe("none");
    expect(gets(BARE, { own: OWN }), "where the entry has none").toBe("web01-preseed from machine");
  });

  it("does nothing for what takes none, and there is none for nothing", () => {
    expect(gets(MEMTEST, { group: group(MEMTEST, WEBS), own: OWN })).toBe("none");
    expect(gets(undefined, { group: group(null, WEBS), own: OWN })).toBe("none");
  });

  it("is not that of a group for something else that reads another format", () => {
    const webs = group(DEBIAN, WEBS);
    expect(gets(ROCKY, { group: webs })).toBe("rhel-kickstart from boot_entry");
    expect(gets(BARE, { group: webs }), "which reads the same").toBe("web-preseed from group");
    expect(gets(UNKNOWN, { group: webs }), "of which nobody knows it").toBe("web-preseed from group");
    expect(gets(ROCKY, { group: group(DEBIAN, file(5, "mine", "other")) })).toBe("mine from group");
    expect(gets(ROCKY, { group: group(null, WEBS) }), "where the group boots nothing").toBe(
      "rhel-kickstart from boot_entry",
    );
  });

  it("is said to be wrong where its installer can’t read it, and nothing takes its place", () => {
    const wrong = "rhel-kickstart is a Kickstart file, and Debian 13 reads a preseed file.";
    expect(answersOf(DEBIAN, { own: KICKSTART })).toEqual({ ...KICKSTART, from: "machine", wrong });
    expect(answersOf(DEBIAN, { group: group(DEBIAN, KICKSTART) })).toEqual({ ...KICKSTART, from: "group", wrong });
    expect(answersOf(ROCKY, { own: OWN })?.wrong).toBe(
      "web01-preseed is a preseed file, and Rocky Linux 10 reads a Kickstart file.",
    );
    const mine = file(5, "mine", "other");
    expect(
      [answersOf(DEBIAN, { own: mine }), answersOf(UNKNOWN, { own: KICKSTART })].map((its) => its?.wrong),
      "but nobody knows it of every file, or of every installer",
    ).toEqual(["", ""]);
    expect(answersOf({ ...UNKNOWN, reads: "other", template: mine }, { own: KICKSTART })?.wrong).toBe("");
  });

  it("has the picture of what it is for", () => {
    expect(pictureFor({ format: "kickstart", wrong: "" }, "rocky")).toBe("rocky");
    expect(pictureFor({ format: "kickstart", wrong: "" }), "that of its format, if nothing is booted").toBe("rhel");
    expect(pictureFor({ format: "kickstart", wrong: "It can’t be read." }, "debian")).toBe("rhel");
  });
});

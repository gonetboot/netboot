// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { machineOf } from "@/__tests__/fleet";
import type { ItsFile, Machine } from "@/api/types";
import type { State } from "@/content/states";
import { storyOf, type Story } from "@/utils/machines";
import { clock } from "@/utils/time";

const at = (hour: number, minute = 0): Date => new Date(2000, 11, 23, hour, minute);
const NOW = at(14, 32);
const MEMTEST = { icon: "memory", system: "Memtest86+ 7", installs: false, usual_minutes: null, last_install: "" };

const story = (state: State, more: Partial<Machine> = {}): Story =>
  storyOf(machineOf("web01", state, { id: 7, ...more }), NOW, { name: "Web servers" });
const began = (then: Date): Partial<Machine> => ({ at: then.toISOString() });

const AGAIN = { words: "Install again…", to: { name: "machine", params: { name: "web01" }, query: { again: null } } };

describe("how a machine is doing", () => {
  it("is said of one that is installed, and was a while ago", () => {
    expect(story("installed", began(at(13, 52)))).toEqual({
      line: "Installed 40 minutes ago",
      said: `Debian 13 was installed on it at ${clock(at(13, 52))}, and it boots from its own disk.`,
      deed: AGAIN,
    });
    expect(story("installed", began(new Date(2000, 10, 30, 15)))).toMatchObject({
      line: "Installed on November\u00a030",
      said: "Debian 13 was installed on it on November\u00a030, and it boots from its own disk.",
    });
  });

  it("knows what is on it from what it would boot now", () => {
    const { said, deed } = story("installed", { ...began(at(9)), system: "Ubuntu 24.04" });
    expect(said).toMatch(/^Debian 13 was installed/);
    expect(deed?.words).toBe("Install Ubuntu 24.04…");
    expect(story("installed", MEMTEST).deed).toEqual({ words: "Boot Memtest86+ 7 once", does: "start" });
  });

  it("is said of one that installs, with how long that takes where anybody can say", () => {
    const now = began(at(14, 28));
    const over = { ...AGAIN, words: "Start over…" };
    expect(story("booting", now)).toEqual({
      line: "Just booted",
      said: `Starting the installer of Debian 13. It began at ${clock(at(14, 28))}.`,
      deed: over,
    });
    expect(story("installing", { ...now, minutes_left: 3 })).toEqual({
      line: "3 minutes left",
      said: `Installing Debian 13. It began at ${clock(at(14, 28))}, and it usually takes 7 minutes here.`,
      deed: over,
    });
    const first = { line: "Installing now", said: `Installing Debian 13. It began at ${clock(at(14, 28))}.` };
    expect(story("installing", { ...now, usual_minutes: null })).toEqual({ ...first, deed: over });
    expect(story("installing", { ...now, system: "Ubuntu 24.04", usual_minutes: 11 })).toEqual({
      ...first,
      deed: { ...AGAIN, words: "Install Ubuntu 24.04 instead…" },
    });
    expect(story("installing", { ...now, ...MEMTEST }).deed, "that is not worth an install").toBeUndefined();
  });

  it("is said of one that has gone silent", () => {
    const more = "It may have lost its power, or be waiting at a question on its screen.";
    expect(story("silent", began(at(11, 20)))).toEqual({
      line: "No word for 3 hours",
      said: `It began installing Debian 13 at ${clock(at(11, 20))}, and has not reported back. ${more}`,
      trouble: { what: "has not reported back", more },
      deed: AGAIN,
    });
    const what = "has not asked for its answer file";
    expect(story("silent", { ...began(at(14, 12)), reason: `It ${what}.` })).toEqual({
      line: "No word for 20 minutes",
      said: `It got its boot script at ${clock(at(14, 12))}, and ${what}. ${more}`,
      trouble: { what, more },
      deed: AGAIN,
    });
  });

  it("is said of one that stopped, with what its installer had to say", () => {
    const stopped = (reason: string): Story => story("stopped", { ...began(at(14, 6)), reason });
    const until = "Until it is installed again it boots from its own disk.";
    expect(stopped("It found no disk to install on.")).toEqual({
      line: "Stopped 26 minutes ago",
      said: `It found no disk to install on. ${until}`,
      trouble: { what: "found no disk to install on", more: "" },
      deed: AGAIN,
    });
    const refused = "It has Secure Boot on, and refused to start Memtest86+ 7.1.";
    expect(story("stopped", { ...MEMTEST, ...began(at(14, 6)), reason: refused })).toMatchObject({
      said: `${refused} Until it is started again it boots from its own disk.`,
      trouble: { what: "has Secure Boot on, and refused to start Memtest86+ 7.1", more: "" },
    });
    const others = {
      "No usable disks were found": "The installer said: No usable disks were found.",
      "It has 3 disks. Say which on its page.": "The installer said: It has 3 disks. Say which on its page.",
      "": "The installer did not say why. The screen of the machine may.",
    };
    for (const [reason, more] of Object.entries(others)) {
      expect(stopped(reason)).toMatchObject({
        said: `${more} ${until}`,
        trouble: { what: "stopped installing", more },
      });
    }
  });

  it("is said of one whose boot entry is not finished, which is where to go", () => {
    expect(story("cannot_boot", { system: "Rescue shell", lacks: ["kernel"], boot_entry_id: 4 })).toEqual({
      line: "Can’t boot",
      said: "It would not start Rescue shell as it is set up: the entry has no kernel yet.",
      trouble: { what: "can’t boot", more: "Rescue shell has no kernel yet." },
      deed: { words: "Open the boot entry", to: { name: "boot-entry", params: { name: "rescue-shell" } } },
    });
    const windows = story("cannot_boot", { system: "Windows 11", lacks: ["boot.sdi", "boot.wim"] });
    expect(windows.trouble?.more).toBe("Windows 11 still needs boot.sdi and boot.wim.");
  });

  it("is said of one whose installer can’t read its answer file, which leads to whoever has chosen that", () => {
    const reason = "rhel-kickstart is a Kickstart file, and Debian 13 reads a preseed file.";
    const having = (from: ItsFile["from"]): Story =>
      story("cannot_boot", {
        group_id: 3,
        boot_entry_id: 4,
        template: { id: 2, name: "rhel-kickstart", format: "kickstart", from, wrong: reason },
        reason,
      });
    expect(having("machine")).toEqual({
      line: "Can’t boot",
      said: `Its installer can’t read its answer file: ${reason} Until it has another one, it goes to its own disk.`,
      trouble: { what: "can’t read its answer file", more: reason },
      deed: { words: "Choose another answer file", to: { name: "machine-edit", params: { name: "web01" } } },
    });
    expect(having("group").deed).toEqual({
      words: "Open its group",
      to: { name: "group", params: { name: "web-servers" } },
    });
    expect(having("boot_entry").deed).toEqual({
      words: "Open the boot entry",
      to: { name: "boot-entry", params: { name: "debian-13" } },
    });
  });

  it("is said of one that waits to be restarted", () => {
    const deed = { words: "Keep its own disk", does: "own_disk" };
    expect(story("ready")).toEqual({
      line: "Installs at its next boot",
      said: "Restart it from the network, and it installs Debian 13. Nothing happens until then.",
      deed,
    });
    expect(story("ready", MEMTEST)).toEqual({
      line: "Starts at its next boot",
      said: "Restart it from the network, and it starts Memtest86+ 7. Nothing happens until then.",
      deed,
    });
  });

  it("is said of one that is left to its own disk, or has nothing else", () => {
    expect(story("own_disk", MEMTEST)).toEqual({
      line: "Boots from its own disk",
      said: "Netboot sends it to its own disk each time. It can be given Memtest86+ 7 whenever you want.",
      deed: { words: "Boot Memtest86+ 7 once", does: "start" },
    });
    expect(story("own_disk", { last_install: "" }).deed?.words).toBe("Install Debian 13…");
    expect(story("nothing", { at: null })).toEqual({
      line: "Nothing to boot yet",
      said: "Neither it nor a group of its own says what it boots. Until then it goes to its own disk.",
      deed: { words: "Choose what it boots", to: { name: "machine-edit", params: { name: "web01" } } },
    });
  });
});

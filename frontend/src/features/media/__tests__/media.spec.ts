// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { machineOf } from "@/__tests__/fleet";
import { refuse, signedIn } from "@/__tests__/server";
import type { SystemInFull } from "@/features/media/api";
import {
  ALL,
  ALL_LOADERS,
  choose,
  comingOf,
  DEBIAN,
  failedOf,
  inWindow,
  loadersOf,
  MEMTEST,
  open,
  opened,
  OFFERS,
  pressOn,
  read,
  said,
  systemOf,
  tile,
} from "@/features/media/__tests__/systems";

// The clock stands still but for the timers, which a test moves on.
beforeEach(() => {
  vi.useFakeTimers({ now: new Date(2000, 11, 23, 14, 32), toFake: ["Date", "setTimeout", "clearTimeout"] });
});
afterEach(() => vi.useRealTimers());

const later = async (ms: number): Promise<void> => {
  vi.advanceTimersByTime(ms);
  await settled();
};
const words = (page: Opened, name: string): string =>
  tile(page, name).findAll(".nb-system-words, .form-text").map(read).join(" ");
const buttons = (page: Opened, name: string): string[] =>
  tile(page, name)
    .findAll("button")
    .map((one) => one.text() || one.attributes("aria-label")!);
const asked = (page: Opened, request: string): number =>
  page.server.asked.mock.calls.filter(([one]) => one === request).length;
const will = (page: Opened): string[] => page.app.findAll("dialog .nb-will li").map(read);

describe("the media", () => {
  it("say of each system how large it is, where it is from and who boots it", async () => {
    const page = await open([
      DEBIAN,
      MEMTEST,
      systemOf(3, "Fedora Server 45", {
        source: "address",
        from: "https://files.example.net:8443/f45.iso",
        bytes: 1.24e9,
        machine_count: 1,
      }),
      systemOf(4, "GhostBSD 25.01", {
        source: "server",
        from: "ghostbsd.iso",
        bytes: 2.1e9,
        boot_entry: null,
        note: "Nothing in this image says which system it is.",
      }),
    ]);
    expect(document.title).toBe("Media · Netboot");
    expect(page.app.findAll("main .grid .nb-system").map((one) => read(one.get(".nb-system-words")))).toEqual([
      "Debian 13 48 MB, from its mirror 6 machines boot it",
      "Memtest86+ 7 6 MB, uploaded by ben Nobody boots it",
      "Fedora Server 45 1.2 GB, from files.example.net:8443 1 machine boots it",
      "GhostBSD 25.01 2.1 GB, from an image on this server It has no boot entry, so nobody can boot it",
    ]);
    expect(tile(page, "GhostBSD 25.01").get(".form-text").text()).toBe(
      "Nothing in this image says which system it is.",
    );
    const links = page.app.findAll("main h2 a").map((one) => one.attributes("href"));
    expect(links).toEqual(["/boot-entries/debian-13", "/boot-entries/memtest86-7", "/boot-entries/fedora-server-45"]);
    expect(
      tile(page, "GhostBSD 25.01")
        .findAll(".dropdown-item")
        .map((one) => one.text()),
    ).toEqual(["Get it again", "Remove…"]);
  });

  it("fill up while one is on its way, and are looked at more often until it is here", async () => {
    const page = await open([comingOf(1, "Debian 13")]);
    const bar = (): (string | undefined)[] => {
      const { "aria-label": name, "aria-valuenow": now } = tile(page, "Debian 13")
        .get("[role=progressbar]")
        .attributes();
      return [name, now];
    };
    expect(words(page, "Debian 13")).toBe("Debian 13 It has just begun On its way");
    expect(bar()).toEqual(["Debian 13", undefined]);
    for (const [now, says, percent] of [
      [{ came: 12e6 }, "12 MB so far On its way", undefined],
      [{ came: 12e6, all: 48e6, seconds_left: 230 }, "12 of 48 MB About 4 minutes left", "25"],
      [
        { came: 24e6, all: 48e6, seconds_left: 5, unpacking: true },
        "24 of 48 MB unpacked Less than a minute left",
        "50",
      ],
      [{ unpacking: true }, "Unpacking it On its way", undefined],
    ] as [Partial<SystemInFull>, string, string | undefined][]) {
      page.server.answers[ALL] = { items: [comingOf(1, "Debian 13", now)] };
      await later(1500);
      expect(words(page, "Debian 13")).toBe(`Debian 13 ${says}`);
      expect(bar()).toEqual(["Debian 13", percent]);
    }
    page.server.answers[ALL] = { items: [DEBIAN] };
    await later(1500);
    expect(words(page, "Debian 13")).toContain("6 machines boot it");
    const before = asked(page, ALL);
    await later(5000);
    expect(asked(page, ALL)).toBe(before);
    await later(5000);
    expect(asked(page, ALL)).toBe(before + 1);
  });

  it("say whom one waits for before it takes the place of another", async () => {
    const waiting = (...waiting_for: string[]): SystemInFull =>
      systemOf(1, "Rocky Linux 9", {
        source: "server",
        from: "rocky-9.6.iso",
        state: "coming",
        again: { source: "server", from: "rocky-9.7.iso", by: "ben" },
        came: 9.8e9,
        all: 9.8e9,
        unpacking: true,
        waiting_for,
      });
    const page = await open([waiting("web01")]);
    expect(words(page, "Rocky Linux 9")).toBe(
      "Rocky Linux 9 9.8 of 9.8 GB unpacked Waiting for web01 to finish installing from the files that are here now.",
    );
    page.server.answers[ALL] = { items: [waiting("web01", "web02", "web03", "web04", "web05")] };
    await later(1500);
    expect(words(page, "Rocky Linux 9")).toContain("Waiting for web01, web02, web03 and 2 more to finish installing");
  });

  it.each([
    ["2000-08-31", true, "End of life since August 31"],
    ["1998-06-30", true, "End of life since June 30, 1998"],
    ["2001-06-02", false, "End of life on June 2, 2001"],
    ["2001-08-31", false, undefined], // which is too far off to be of interest
    [null, false, undefined],
  ])("say when the end of life of a system is or soon will be: %s", async (end_of_life, ended, says) => {
    const page = await open([systemOf(1, "Debian 11", { version: "11", end_of_life, ended })]);
    const chip = tile(page, "Debian 11").find(".badge");
    expect(chip.exists() ? read(chip) : undefined).toBe(says);
  });

  it("say what can be got, and lead to getting it", async () => {
    const page = await open([DEBIAN]);
    const shop = tile(page, "Get another");
    expect(shop.findAll("h3").map((one) => one.text())).toEqual([
      "Fetched from their own mirrors",
      "From an image you have",
    ]);
    expect(shop.findAll(".nb-row-words").map(read)).toEqual([
      "Debian 13, 12 End of life: 11",
      "Arch Linux Rolling",
      "Windows Server 2025, 2022",
      "Something else Any image that boots",
    ]);
    await pressOn(page, "Get Something else");
    expect(inWindow(page, "h2")).toBe("Get something else");
  });

  it.each([
    ["2001-01-02", ["Debian 14"], "Debian 14 is new.", "January 2, 2001"],
    ["2000-12-20", ["Debian 14", "Fedora Server 46"], "Debian 14 and Fedora Server 46 are new.", "December 20"],
    ["2000-12-20", [], "The list is newer now, with no new system in it.", "December 20"],
    ["2000-12-19", [], "There is nothing new.", "December 19"],
  ])("have the newest list of what can be got, from %s with %j", async (updated, added, words, day) => {
    const page = await open([DEBIAN], { "POST /media/store": { updated, new: added } });
    const shop = tile(page, "Get another");
    const foot = "stands before what is past its end of life.";
    expect(read(shop.get("p"))).toBe(`This list is from December 19. ${foot}`);
    page.server.answers["GET /media/store"] = { items: OFFERS.slice(0, 1), updated };
    await page.press("Check for new systems");
    expect(said()).toEqual([[words]]);
    expect(read(shop.get("p"))).toBe(`This list is from ${day}. ${foot}`);
    expect(shop.findAll(".nb-row-words")).toHaveLength(1);
  });

  it("say why the newest list could not be got, and keep the one that is here", async () => {
    const why = "raw.githubusercontent.com does not answer.";
    const page = await open([DEBIAN], { "POST /media/store": refuse(503, why) });
    await page.press("Check for new systems");
    expect(said()).toEqual([["The newest list could not be got.", why]]);
    expect(tile(page, "Get another").findAll(".nb-row-words")).toHaveLength(4);
    expect(buttons(page, "Get another")).toContain("Check for new systems");
  });

  it("say how to begin while there are none", async () => {
    const page = await open([], { "GET /media/store": { items: OFFERS.slice(0, 2), updated: "2000-12-19" } });
    expect(read(page.app.get("main .alert"))).toContain("Nothing is here yet. Choose the first system");
    expect(tile(page, "Get a system").findAll("h3")).toHaveLength(1);
  });

  it("are only looked at by a viewer, who is not told what there is to get", async () => {
    const viewer = { "GET /auth": signedIn({ role: "viewer" }) };
    const systems = [DEBIAN, comingOf(2, "Debian 12"), failedOf(3, "Debian 11")];
    const page = await open(systems, { ...viewer, "GET /media/bootloaders": loadersOf(["ipxe.efi"]) });
    expect(page.app.findAll("main button:not([aria-pressed])")).toEqual([]);
    expect(asked(page, "GET /media/store")).toBe(0);
    page.app.unmount();
    const none = await open([], viewer);
    expect(read(none.app.get(".nb-empty"))).toBe(
      "Nothing is here yet Machines can boot the systems that an operator gets.",
    );
  });
});

describe("a system that did not get here", () => {
  const again = { source: "mirror", from: "https://deb.debian.org/debian", by: "ben" } as const;
  it.each<[Partial<SystemInFull>, string, string, string[]]>([
    [
      { came: 20e6, all: 48e6 },
      "Debian 13 stopped at 20 of 48 MB",
      "deb.debian.org does not answer. What came so far is kept, so trying again goes on from there.",
      ["Try again", "From elsewhere…", "Remove"],
    ],
    [
      { source: "upload", from: "debian.iso", came: 20e6, all: 48e6, reason: "The upload broke off." },
      "Debian 13 stopped at 20 of 48 MB",
      "The upload broke off.",
      ["Upload it again…", "Remove"],
    ],
    [
      { source: "server", from: "debian.iso", came: 48e6, all: 48e6, reason: "There is no such image." },
      "Debian 13 is not here",
      "There is no such image.",
      ["Try again", "From elsewhere…", "Remove"],
    ],
    [
      { files: 2, again },
      "Getting Debian 13 again did not work",
      "deb.debian.org does not answer. Machines go on booting the one that is here.",
      ["Try again", "Leave it as it is"],
    ],
    [
      { files: 2, source: "upload", again: { source: "address", from: "https://x.example.net/a.iso", by: "ben" } },
      "Getting Debian 13 again did not work",
      "deb.debian.org does not answer. Machines go on booting the one that is here.",
      ["Try again", "From elsewhere…", "Leave it as it is"],
    ],
  ])("says why, and what can be done about it (%#)", async (more, title, says, want) => {
    const page = await open([failedOf(1, "Debian 13", more)]);
    expect(words(page, title)).toBe(`${title} ${says}`);
    expect(buttons(page, title)).toEqual(want);
  });

  it("is tried again at once, and that is said", async () => {
    const page = await open([failedOf(1, "Debian 13")]);
    const coming = comingOf(1, "Debian 13");
    page.server.answers["POST /media/1/again"] = coming;
    page.server.answers[ALL] = { items: [coming] };
    await page.press("Try again");
    expect(page.server.asked).toHaveBeenCalledWith("POST /media/1/again", {});
    expect(said()).toEqual([["Debian 13 is on its way.", "It goes on when you leave this page."]]);
    expect(buttons(page, "Debian 13")).toEqual(["Stop getting Debian 13"]);
  });

  it.each([
    [refuse(409, "Debian 13 is on its way already."), "Debian 13 is on its way already."],
    [
      refuse(422, "from: gone", { fields: { from: "There is no such image any more." } }),
      "There is no such image any more.",
    ],
  ])("stays when the server refuses to try it again (%#)", async (refused, why) => {
    const page = await open([failedOf(1, "Debian 13")], { "POST /media/1/again": refused });
    await page.press("Try again");
    expect(said()).toEqual([["Debian 13 can’t be got again.", why]]);
  });

  it("is left as it was, where it is here already", async () => {
    const page = await open([failedOf(1, "Debian 13", { files: 2, again })], { "POST /media/1/cancel": undefined });
    page.server.answers[ALL] = { items: [DEBIAN] };
    await page.press("Leave it as it is");
    expect(page.server.asked).toHaveBeenCalledWith("POST /media/1/cancel");
    expect(buttons(page, "Debian 13")).toContain("Get it again");
  });

  it("is removed without being asked about, because nothing of it is here", async () => {
    const page = await open([failedOf(1, "Debian 13")], { "DELETE /media/1": undefined });
    page.server.answers[ALL] = { items: [] };
    await page.press("Remove");
    expect(page.server.asked).toHaveBeenCalledWith("DELETE /media/1");
    expect(said()).toEqual([["Debian 13 is removed."]]);
    expect(opened(page)).toBe(false);
    expect(document.activeElement?.id, "its button is gone").toBe("main");
  });
});

describe("removing a system", () => {
  const origin = (more: Partial<SystemInFull>): SystemInFull => systemOf(1, "Debian 13", { by: "ben", ...more });
  it.each<[string, SystemInFull, string]>([
    ["mirror", origin({}), "To have it back, get it again It is fetched from deb.debian.org."],
    [
      "address",
      origin({ source: "address", from: "https://x.example.net/a.iso" }),
      "To have it back, get it again It came from x.example.net.",
    ],
    [
      "upload that a mirror has",
      origin({ source: "upload", from: "a.iso" }),
      "To have it back, upload it again It was an image from ben.",
    ],
    [
      "upload",
      origin({ source: "upload", from: "a.iso", system: "windows-server" }),
      "To have it back, upload it again It was an image from ben, and no mirror has it.",
    ],
    [
      "image on the server",
      origin({ source: "server", from: "a.iso" }),
      "The image that it came from stays It is a.iso, on this server.",
    ],
  ])("says how to have it back from its %s", async (_, system, back) => {
    const page = await open([system]);
    await choose(page, "Debian 13", "Remove…");
    expect(will(page)).toEqual([
      "Its files go 48 MB on this server.",
      "Its boot entry goes with it It can’t be chosen for a machine any more.",
      back,
    ]);
  });

  it("asks first, and does it", async () => {
    const page = await open([DEBIAN, MEMTEST], { "DELETE /media/2": refuse(409, "Memtest86+ 7 is on its way.") });
    page.server.answers[`${ALL}/2`] = {
      ...MEMTEST,
      boot_entries: ["Memtest86+ 7", "Memory"].map((name, i) => ({ id: i, name })),
    };
    await choose(page, "Memtest86+ 7", "Remove…");
    expect(inWindow(page, "h2")).toBe("Remove Memtest86+ 7?");
    expect(will(page)[1]).toBe("Its boot entries go with it These are Memtest86+ 7 and Memory.");
    await page.press("Remove");
    expect(inWindow(page, "[role=alert]")).toBe("Memtest86+ 7 is on its way.");
    page.server.answers["DELETE /media/2"] = undefined;
    page.server.answers[ALL] = { items: [DEBIAN] };
    await page.press("Remove");
    expect(said()).toEqual([["Memtest86+ 7 is removed."]]);
    expect(opened(page)).toBe(false);
    expect(document.activeElement?.id, "its tile is gone").toBe("main");
    expect(page.app.findAll("main .nb-system")).toHaveLength(1);
  });

  it("asks also where no entry boots it, and can be given up", async () => {
    const page = await open([systemOf(1, "Debian 13", { boot_entry: null, boot_entries: [] })]);
    await choose(page, "Debian 13", "Remove…");
    expect(will(page)).toHaveLength(2);
    await page.press("Cancel");
    expect(opened(page)).toBe(false);
  });

  it("is not done while a group or a machine boots it, and says who", async () => {
    const page = await open([DEBIAN]);
    const web = { id: 3, name: "Web servers" };
    page.server.answers[`${ALL}/1`] = {
      ...DEBIAN,
      groups: [web],
      machines: [1, 2].map((id) => machineOf(`web0${id}`, "installed", { id, group_id: web.id })),
    };
    await choose(page, "Debian 13", "Remove…");
    expect(inWindow(page, "h2")).toBe("Debian 13 can’t be removed yet");
    expect(inWindow(page, ".nb-apps")).toContain("web01");
    await page.press("Close");
    expect(opened(page)).toBe(false);
  });

  it("says when the server does not let anybody look", async () => {
    const page = await open([DEBIAN], { [`${ALL}/1`]: refuse(404, "There is no such system.") });
    await choose(page, "Debian 13", "Remove…");
    expect(said()).toEqual([["Debian 13 can’t be removed.", "There is no such system."]]);
  });
});

describe("stopping a system that is on its way", () => {
  it.each<[Partial<SystemInFull>, string, string]>([
    [{}, "Nothing of it is here yet.", "No machine changes Nobody boots it yet."],
    [{ came: 12e6 }, "12 MB of it are here.", "No machine changes Nobody boots it yet."],
    [
      { came: 12e6, all: 48e6, machine_count: 1 },
      "12 of its 48 MB are here.",
      "1 machine waits for it It can’t boot there until it is here.",
    ],
    [
      { came: 1e6, all: 48e6, unpacking: true, files: 2 },
      "All of it came, and it is being unpacked.",
      "The one that is here stays Machines go on booting it.",
    ],
    [
      { came: 48e6, all: 48e6, unpacking: true, waiting_for: ["web01", "web02"], files: 2 },
      "All of it came, and it waits for web01 and web02 to finish installing.",
      "The one that is here stays Machines go on booting it.",
    ],
  ])("says what is lost by it (%#)", async (more, says, machines) => {
    const page = await open([comingOf(1, "Debian 13", more)]);
    await pressOn(page, "Stop getting Debian 13");
    expect(inWindow(page, "h2")).toBe("Stop getting Debian 13?");
    expect(inWindow(page, "p")).toBe(says);
    expect(will(page)).toEqual(["What came so far goes Getting it later starts from nothing.", machines]);
  });

  it("is done once somebody has said so", async () => {
    const page = await open([comingOf(1, "Debian 13")], { "POST /media/1/cancel": undefined });
    await pressOn(page, "Stop getting Debian 13");
    await page.press("Cancel");
    expect(opened(page)).toBe(false);
    await pressOn(page, "Stop getting Debian 13");
    page.server.answers[ALL] = { items: [] };
    await page.press("Stop it");
    expect(page.server.asked).toHaveBeenCalledWith("POST /media/1/cancel");
    expect(said()).toEqual([["Getting Debian 13 is stopped."]]);
    expect(opened(page)).toBe(false);
  });

  it("is not asked about any more once all of it is here", async () => {
    const page = await open([comingOf(1, "Debian 13")]);
    await pressOn(page, "Stop getting Debian 13");
    page.server.answers[ALL] = { items: [DEBIAN] };
    await later(1500);
    expect(opened(page)).toBe(false);
  });
});

describe("the bootloaders", () => {
  const LOADERS = "GET /media/bootloaders";
  const GET = "POST /media/bootloaders";
  const machinesOnly = ALL_LOADERS.slice(0, -1);
  const notGot = failedOf(9, "iPXE bootloaders", { reason: "boot.ipxe.org does not answer." });

  it.each([
    [
      ALL_LOADERS,
      "Machines can’t start: the bootloaders are missing",
      "Every machine loads one of these first, whatever it boots after. They are fetched from boot.ipxe.org and github.com, which takes a few seconds.",
      "Get them",
    ],
    [
      machinesOnly.slice(0, 2),
      "Some machines can’t start: 2 of the 5 bootloaders are missing",
      "Every machine loads one of these first, whatever it boots after. They are fetched from boot.ipxe.org and github.com, which takes a few seconds.",
      "Get them",
    ],
    [
      ["ipxe.efi"],
      "Some machines can’t start: 1 of the 5 bootloaders is missing",
      "Every machine loads one of these first, whatever it boots after. It is fetched from boot.ipxe.org and github.com, which takes a few seconds.",
      "Get it",
    ],
    [
      ["wimboot"],
      "Windows can’t start: its bootloader is missing",
      "It is what starts Windows PE on a machine, and every Windows is installed from that. It is fetched from boot.ipxe.org and github.com, which takes a few seconds.",
      "Get it",
    ],
  ])("say what cannot start without them (%#)", async (missing, title, says, button) => {
    const page = await open([], { [LOADERS]: loadersOf(missing) });
    const need = tile(page, title);
    expect(read(need.get("p"))).toBe(says);
    expect(need.get("button").text()).toBe(button);
  });

  it("are got, which is seen like a system that comes and that nobody can stop", async () => {
    const page = await open([], { [LOADERS]: loadersOf(ALL_LOADERS, notGot), [GET]: refuse(507, "The disk is full.") });
    const need = tile(page, "Machines can’t start: the bootloaders are missing");
    expect(read(need.get("p"))).toContain("Getting them did not work: boot.ipxe.org does not answer.");
    await page.press("Try again");
    expect(said()).toEqual([["The bootloaders could not be got.", "The disk is full."]]);

    const coming = loadersOf(ALL_LOADERS, comingOf(9, "iPXE bootloaders", { icon: "other" }));
    page.server.answers[GET] = coming;
    page.server.answers[LOADERS] = coming;
    await page.press("Try again");
    expect(buttons(page, "iPXE bootloaders")).toEqual([]);
    expect(page.app.find(".nb-need").exists()).toBe(false);
    page.server.answers[LOADERS] = loadersOf([], systemOf(9, "iPXE bootloaders"));
    await later(1500);
    expect(read(page.app.get("main .nb-rows-tight"))).toBe(
      "Bootloaders All 5 are here. Every machine loads one of these first, whatever it boots after Get them again",
    );
  });

  it("can be got again, and say when that did not work", async () => {
    const page = await open([], { [LOADERS]: loadersOf([], notGot), [GET]: loadersOf() });
    expect(read(page.app.get("main .nb-rows-tight"))).toContain(
      "Getting them again did not work: boot.ipxe.org does not answer.",
    );
    page.server.answers[LOADERS] = loadersOf([], comingOf(9, "iPXE bootloaders"));
    await page.press("Get them again");
    expect(page.server.asked).toHaveBeenCalledWith(GET);
    expect(page.app.find("main .nb-rows-tight button").exists()).toBe(false);
  });
});

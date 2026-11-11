// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { machineOf } from "@/__tests__/fleet";
import { refuse, signedIn, STATUS, type Answer } from "@/__tests__/server";
import type { Machine, MachineEvent } from "@/api/types";
import { ALL_LOADERS, comingOf, failedOf, loadersOf, systemOf } from "@/features/media/__tests__/systems";
import type { System } from "@/features/media/api";
import type { GroupInShort, Overview, Some } from "@/features/overview/api";
import type { Role } from "@/content/roles";
import type { Status } from "@/stores/status";
import { useToastsStore } from "@/stores/toasts";

const NOW = new Date(2000, 11, 23, 14, 32);
const before = (minutes: number): string => new Date(NOW.getTime() - minutes * 60_000).toISOString();
beforeEach(() => void vi.useFakeTimers({ now: NOW }));
afterEach(() => void vi.useRealTimers());

const some = (...machines: Machine[]): Some => ({ count: machines.length, machines });
const several = (count: number, of: (i: number) => Machine): Machine[] =>
  Array.from({ length: count }, (_, i) => of(i + 1));

const NODE07 = machineOf("k8s-node07", "installing", {
  id: 17,
  group_id: 2,
  icon: "ubuntu",
  percent: 82,
  minutes_left: 2,
});
const NODE08 = machineOf("k8s-node08", "booting", { id: 18, group_id: 2, icon: "ubuntu", percent: 2 });
const CEPH04 = machineOf("ceph04", "stopped", {
  ...{ id: 24, group_id: 3, icon: "rocky", system: "Rocky Linux 9", last_install: "Rocky Linux 9" },
  ...{ at: before(26), reason: "It found no disk to install on." },
});
const CEPH05 = machineOf("ceph05", "installed", { id: 25, group_id: 3, icon: "rocky", installed_at: before(40) });
const BENCH01 = machineOf("bench01", "own_disk", { id: 31, icon: "memory" });

function group(id: number, name: string, entry: string, of: Some, more: Partial<GroupInShort> = {}): GroupInShort {
  const installed = of.machines.filter(({ state }) => state === "installed").length;
  return { id, name, boot_entry: { id, name: entry, icon: "debian" }, paused: false, installed, ...of, ...more };
}

// QUIET is a server on which nothing goes on, and DAY one on a normal day.
const QUIET: Overview = {
  machines: 4,
  installing: some(),
  needing: some(),
  groups: [group(3, "Storage", "Rocky Linux 9", some(CEPH05))],
  alone: some(BENCH01),
  last_installed: CEPH05,
  strangers: { count: 0, items: [] },
  begun: true,
  can_boot: false,
};
const DAY: Overview = {
  ...QUIET,
  machines: 24,
  installing: some(NODE07, NODE08),
  needing: some(CEPH04),
  groups: [
    group(3, "Storage", "Rocky Linux 9", some(CEPH04, CEPH05)),
    group(2, "Kubernetes", "Ubuntu 24.04", some(NODE07, NODE08)),
    group(4, "Hypervisors", "Proxmox VE 9", some(), { boot_entry: null }),
  ],
  strangers: {
    count: 2,
    items: [
      { mac: "9c:6b:00:1e:42:a7", address: "10.20.0.151", times: 3, first_at: before(9), last_at: before(2) },
      { mac: "9c:6b:00:1e:42:b1", address: "10.20.0.152", times: 1, first_at: before(6), last_at: before(6) },
    ],
  },
};
const event = (id: number, more: Partial<MachineEvent> = {}): MachineEvent => ({
  ...{ id, at: before(id), kind: "booted", machine: NODE08 },
  ...{ mac: "", address: "", system: "", person: "", detail: "", seconds: 0, ...more },
});

const NEW: Overview = {
  ...{ machines: 0, installing: some(), needing: some(), groups: [], alone: some(), last_installed: null },
  ...{ strangers: { count: 0, items: [] }, begun: false, can_boot: false },
};

const ALL = "GET /overview";
const MEDIA = "GET /media";
const LOADERS = "GET /media/bootloaders";
const EVENTS = "GET /events?limit=4";
const zone = encodeURIComponent(new Intl.DateTimeFormat().resolvedOptions().timeZone);
const DAYS = `GET /installs/days?time_zone=${zone}`;

async function open(overview: Answer, answers: Record<string, Answer> = {}, role: Role = "operator"): Promise<Opened> {
  const days = several(30, () => BENCH01).map((_, i) => {
    const date = new Date(Date.UTC(2000, 10, 24 + i)).toISOString().slice(0, 10);
    return { date, finished: i % 10 === 9 ? 13 : 0, stopped: 0 };
  });
  const page = await openApp("/no/such/page", {
    "GET /auth": signedIn({ role }),
    [ALL]: overview,
    [EVENTS]: { items: [event(1), event(2, { kind: "stranger", machine: null, mac: "9c:6b:00:1e:42:a7" })], next: 2 },
    [DAYS]: { days, usual_minutes: 9 },
    [MEDIA]: { items: [] },
    ...answers,
  });
  const component = { render: () => null };
  for (const [name, path] of [
    ["machine", "/machines/:name"],
    ["machines", "/machines"],
  ] as const)
    page.router.addRoute({ path, name, component });
  await page.router.push("/");
  await settled();
  return page;
}

// said is all that something says, with a space between the words of its parts.
function said({ element }: { element: Element }): string {
  const parts = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
  let words = "";
  while (parts.nextNode()) words += ` ${parts.currentNode.textContent}`;
  return words.replace(/\s+/g, " ").trim();
}
const texts = (page: Opened, of: string): string[] => page.app.findAll(of).map(said);
const titles = (page: Opened): string[] => texts(page, ".nb-board h2");
const tile = (page: Opened, title: string) =>
  page.app.findAll(".nb-board .card").find((one) => one.get("h2").text() === title)!;
// links is where the links in a tile lead, by what they say.
const links = (page: Opened, title: string): string[][] =>
  tile(page, title)
    .findAll("a")
    .map((one) => [said(one), one.attributes("href")!]);
const lead = (page: Opened): string => said(page.app.get(".nb-head-words p"));

describe("the overview", () => {
  it("shows what goes on, who needs somebody, and every machine", async () => {
    const page = await open(DAY);
    expect(texts(page, ".nb-head-words")).toEqual(["Good afternoon, alice Saturday, December 23"]);
    expect(page.app.get(".nb-head > .btn").attributes("href")).toBe("/machines?add");
    expect(titles(page), "a group without machines is not here").toEqual([
      "Installing now",
      "ceph04 found no disk to install on",
      "Asked to boot",
      "Storage",
      "Kubernetes",
      "On their own",
      "This server",
      "Last 30 days",
      "Lately",
    ]);
    expect(said(tile(page, "Installing now"))).toBe(
      "Installing now 2 of 24 machines k8s-node07 2 min left k8s-node08 Just booted",
    );
    expect(tile(page, "Installing now").findAll(".nb-ico-xl")).toHaveLength(2);
    expect(said(tile(page, "Asked to boot"))).toBe(
      "Asked to boot 2 new 1e:42:a7 3 times, 2 min ago 1e:42:b1 Once, 6 min ago Add them…",
    );
    expect(links(page, "Asked to boot")).toEqual([["Add them…", "/machines?add=asked"]]);
    expect(said(tile(page, "Storage"))).toBe("Storage Rocky Linux 9 ceph04 Stopped ceph05");
    expect(links(page, "Kubernetes")).toEqual([
      ["k8s-node07 2 min left", "/machines/k8s-node07"],
      ["k8s-node08 Booting", "/machines/k8s-node08"],
    ]);
    expect(said(tile(page, "On their own"))).toBe("On their own bench01 Own disk");
  });

  it("says why a machine needs somebody, and what can be done", async () => {
    const page = await open(DAY);
    const need = tile(page, "ceph04 found no disk to install on");
    expect(said(need.get("p"))).toMatch(/^It stopped at (2:06 PM|14:06)\. The other one in Storage installed fine\.$/);
    expect(links(page, "ceph04 found no disk to install on")).toEqual([
      ["Install again…", "/machines/ceph04?again"],
      ["See why", "/machines/ceph04"],
    ]);
  });

  it("leads to the boot entry that a machine cannot boot", async () => {
    const bench = {
      ...BENCH01,
      state: "cannot_boot" as const,
      boot_entry_id: 5,
      system: "Memtest86+",
      lacks: ["kernel"],
    };
    const page = await open({ ...QUIET, needing: some(bench), alone: some(bench) });
    expect(said(tile(page, "bench01 can’t boot").get("p"))).toBe("Memtest86+ has no kernel yet.");
    expect(links(page, "bench01 can’t boot")).toEqual([
      ["Open the boot entry", "/boot-entries/memtest86"],
      ["See why", "/machines/bench01"],
    ]);
  });

  it("lists the machines that need somebody where they are several", async () => {
    const silent = machineOf("web06", "silent", { id: 6, at: before(190) });
    const page = await open({ ...QUIET, needing: some(CEPH04, silent) });
    expect(said(tile(page, "2 machines need you"))).toBe(
      "2 machines need you ceph04 Found no disk to install on web06 Has not reported back",
    );
    expect(links(page, "2 machines need you").map(([, to]) => to)).toEqual(["/machines/ceph04", "/machines/web06"]);
  });

  it("lists the first of them where they are many", async () => {
    const stopped = several(9, (id) => machineOf(`web0${id}`, "stopped", { id }));
    const page = await open({ ...QUIET, needing: some(...stopped) });
    expect(texts(page, ".nb-need li b")).toEqual(["web01", "web02", "web03"]);
    expect(links(page, "9 machines need you").at(-1)).toEqual(["See all of them", "/machines?show=need"]);
  });

  it("shows many that install as small as all others, and where the rest of them are", async () => {
    const installing = { count: 14, machines: several(11, (id) => machineOf(`web${id}`, "installing", { id })) };
    const page = await open({
      ...QUIET,
      machines: 1400,
      installing,
      groups: [group(3, "Storage", "", { count: 1200, machines: installing.machines })],
      alone: installing,
    });
    expect(said(tile(page, "Installing now").get("header"))).toBe("Installing now 14 of 1,400 machines");
    expect(tile(page, "Installing now").findAll(".nb-ico-xl")).toHaveLength(0);
    expect(links(page, "Installing now")).toHaveLength(12);
    expect(links(page, "Installing now").at(-1)).toEqual(["+3 and more", "/machines?show=installing"]);
    expect(links(page, "Storage").at(-1)).toEqual(["+1,189 and more", "/groups/storage"]);
    expect(links(page, "On their own").at(-1)).toEqual(["+3 and more", "/machines"]);
  });

  it("says of a group that none of its machines boots from here", async () => {
    const page = await open({
      ...QUIET,
      groups: [group(3, "Storage", "Rocky Linux 9", some(CEPH05), { paused: true })],
    });
    expect(said(tile(page, "Storage"))).toBe("Storage Network boot is off ceph05");
  });

  it("is quiet when nothing installs", async () => {
    const page = await open(QUIET);
    expect(lead(page)).toMatch(/^Nothing is installing\. The last one, ceph05, finished at (1:52 PM|13:52)\.$/);
    expect(titles(page)).toEqual(["Storage", "On their own", "This server", "Last 30 days", "Lately"]);
  });

  it("says only which day it is where nothing was ever installed", async () => {
    const page = await open({ ...QUIET, last_installed: null });
    expect(lead(page)).toBe("Saturday, December 23");
  });

  it("offers one that asked to boot by itself", async () => {
    const page = await open({ ...DAY, strangers: { count: 1, items: DAY.strangers.items.slice(1) } });
    expect(said(tile(page, "Asked to boot"))).toBe("Asked to boot 1 new 1e:42:b1 Once, 6 min ago Add it…");
  });

  it("offers a viewer nothing that they may not do", async () => {
    const page = await open(DAY, {}, "viewer");
    expect(page.app.find(".nb-head > .btn").exists()).toBe(false);
    expect(links(page, "ceph04 found no disk to install on")).toEqual([["See why", "/machines/ceph04"]]);
    expect(links(page, "Asked to boot")).toEqual([]);
  });

  it("keeps up with what goes on", async () => {
    const page = await open(DAY);
    page.server.answers[ALL] = QUIET;
    page.server.answers[EVENTS] = {
      items: [event(1, { kind: "finished", system: "Ubuntu 24.04", seconds: 540 })],
      next: null,
    };
    vi.advanceTimersByTime(10_000);
    await settled();
    expect(titles(page)).not.toContain("Installing now");
    expect(texts(page, ".nb-late li > span")).toEqual(["k8s-node08 finished installing Ubuntu 24.04, in 9 minutes"]);
  });

  it("says why it can’t tell", async () => {
    const page = await open(refuse(500, "The database is busy."));
    expect(said(page.app.get("main [role=alert]"))).toBe("The database is busy. Try again");
    page.server.answers[ALL] = QUIET;
    await page.press("Try again");
    expect(titles(page)).toContain("Storage");
  });
});

describe("what it says of what happened", () => {
  it("is how many installed lately, and the last few things", async () => {
    const page = await open(DAY);
    expect(said(tile(page, "Last 30 days").get("p"))).toBe("39 installs");
    expect(texts(page, ".nb-axis span")).toEqual(["Nov 24", "Today"]);
    expect(texts(page, ".nb-late li")).toEqual([
      expect.stringMatching(/^(2:31 PM|14:31) ?k8s-node08 fetched its boot script$/),
      expect.stringMatching(/^(2:30 PM|14:30) ?1e:42:a7 asked to boot, and nobody has added it$/),
    ]);
    expect(page.app.get(".nb-late li:last-child b").attributes("title"), "all of its MAC").toBe("9c:6b:00:1e:42:a7");
    expect(links(page, "Lately")).toEqual([["All of it", "/activity"]]);
  });

  it("is one install, or none and nothing", async () => {
    const page = await open(QUIET, {
      [DAYS]: {
        days: [
          { date: "2000-12-22", finished: 0, stopped: 0 },
          { date: "2000-12-23", finished: 1, stopped: 2 },
        ],
      },
      [EVENTS]: { items: [], next: null },
    });
    expect(said(tile(page, "Last 30 days").get("p"))).toBe("1 install");
    expect(said(tile(page, "Lately"))).toBe("Lately Nothing yet. What machines do is written down here.");
  });

  it("is why that can’t be told, while the rest is shown", async () => {
    const busy = refuse(500, "The database is busy.");
    const page = await open(QUIET, { [DAYS]: busy, [EVENTS]: busy });
    expect(said(tile(page, "Last 30 days"))).toBe("Last 30 days The database is busy.");
    expect(said(tile(page, "Lately"))).toBe("Lately The database is busy.");
    expect(titles(page)).toContain("Storage");
  });
});

describe("the systems that are ready to install", () => {
  const DEBIAN = systemOf(1, "Debian 13");
  const media = (...items: System[]): Record<string, Answer> => ({ [MEDIA]: { items } });

  it("are here, or on their way", async () => {
    const windows = comingOf(6, "Windows Server 2025", { icon: "windows", came: 3.4e9, all: 5.6e9 });
    const rocky = comingOf(7, "Rocky Linux 9", { icon: "rocky" });
    const memtest = systemOf(5, "Memtest86+ 7", { icon: "memory", bytes: 6e6, boot_entry: null });
    const page = await open(DAY, media(windows, DEBIAN, rocky, memtest));
    expect(said(tile(page, "Ready to install").get("header"))).toBe("Ready to install Media on this server All media");
    expect(links(page, "Ready to install"), "one without a boot entry leads to where somebody can make it one").toEqual(
      [
        ["All media", "/media"],
        ["Debian 13 48 MB", "/boot-entries/debian-13"],
        ["Memtest86+ 7 6 MB", "/media"],
        ["Windows Server 2025 3.4 of 5.6 GB", "/media"],
        ["Rocky Linux 9 It has just begun", "/media"],
        ["Get another From its maker", "/media"],
      ],
    );
    const filled = tile(page, "Ready to install").findAll<HTMLElement>(".nb-ico-filled");
    expect(filled.map(({ element }) => element.style.getPropertyValue("--nb-percent"))).toEqual(["61", "0"]);
  });

  it("begin with one that did not get here, and say how many more there are", async () => {
    const many = Array.from({ length: 12 }, (_, i) => systemOf(i + 1, `System ${i + 1}`));
    const page = await open(DAY, media(...many, failedOf(20, "Debian 12")));
    const all = links(page, "Ready to install").map(([words]) => words);
    expect(all.slice(1, 3)).toEqual(["Debian 12 Stopped", "System 1 48 MB"]);
    expect(all.slice(-2)).toEqual(["+3 and more", "Get another From its maker"]);
    expect(all, "twelve, and what is in the title").toHaveLength(13);
  });

  it("can’t be got by a viewer, and are no tile where there are none", async () => {
    const page = await open(DAY, media(DEBIAN), "viewer");
    expect(links(page, "Ready to install").map(([words]) => words)).toEqual(["All media", "Debian 13 48 MB"]);
    page.server.answers[MEDIA] = { items: [] };
    vi.advanceTimersByTime(10_000);
    await settled();
    expect(titles(page)).not.toContain("Ready to install");
  });
});

describe("the first day", () => {
  const lacking = (missing: number): Record<string, Answer> => ({
    "GET /status": { ...STATUS, bootloaders: { all: 5, missing } },
    [LOADERS]: loadersOf(ALL_LOADERS.slice(0, missing)),
  });
  const steps = (page: Opened): string[] => texts(page, ".nb-first > li");
  const lit = (page: Opened): number => page.app.findAll(".nb-first-lit").length;
  const buttons = (page: Opened): string[] => texts(page, ".nb-first .btn");

  it("has four things to do, and a button for the next of them", async () => {
    const page = await open(NEW, lacking(0));
    expect(said(page.app.get("h1"))).toBe("Welcome, alice");
    expect(lead(page)).toBe("Four things, and the first machine installs itself.");
    expect(page.app.find(".nb-head > .btn").exists(), "it has a place among the four").toBe(false);
    expect(steps(page)).toEqual([
      "Get the bootloaders (done) The five small files a machine starts from. They are here.",
      "Get a system Debian, Ubuntu, Rocky, Windows and others, from whoever makes them. Get one",
      "Add a machine Its name and its MAC. What it boots, you pick by its icon.",
      "Have them boot from here Netboot can tell them itself, or your DHCP server can.",
    ]);
    expect(lit(page), "what is done, and what is next").toBe(2);
    expect(page.app.get(".nb-first a.btn").attributes("href")).toBe("/media");
    expect(said(tile(page, "This server"))).toBe(
      "This server Everything it does is running TFTP Port 69 HTTP boot Port 8080 Bootloaders All 5 here DHCP Off until you say",
    );
    expect(page.app.findAll(".nb-board .card"), "nothing of what happened, for nothing has").toHaveLength(1);
  });

  it("gets the bootloaders at a press, and goes on meanwhile", async () => {
    const page = await open(NEW, lacking(5));
    expect(texts(page, ".nb-services li")).toContain("Bootloaders Not here yet");
    expect(buttons(page)).toEqual(["Get them"]);
    page.server.answers["POST /media/bootloaders"] = refuse(507, "The disk is full.");
    await page.press("Get them");
    const { items } = useToastsStore();
    expect(items.map(({ words, more }) => [words, more])).toEqual([
      ["The bootloaders could not be got.", "The disk is full."],
    ]);

    const coming = loadersOf(ALL_LOADERS, comingOf(9, "iPXE bootloaders"));
    page.server.answers["POST /media/bootloaders"] = page.server.answers[LOADERS] = coming;
    await page.press("Get them");
    expect(steps(page)[0]).toContain("They are on their way.");
    expect(buttons(page), "nobody has to wait for them").toEqual(["Get one"]);

    page.server.answers[LOADERS] = loadersOf([], systemOf(9, "iPXE bootloaders"));
    page.server.answers["GET /status"] = STATUS;
    vi.advanceTimersByTime(1000);
    await settled();
    expect(steps(page)[0]).toContain("They are here.");
    expect(texts(page, ".nb-services li"), "without waiting for its turn").toContain("Bootloaders All 5 here");
  });

  it("says of a server that has only some of them how many", async () => {
    const page = await open(NEW, lacking(2));
    expect(texts(page, ".nb-services li")).toContain("Bootloaders 3 of 5 here");
    expect(page.app.find(".nb-need").exists(), "nothing is amiss yet").toBe(false);
  });

  it("shows the machines that there are, and says when all of it is ready", async () => {
    const web01 = machineOf("web01", "ready", { id: 1 });
    const page = await open(
      { ...NEW, machines: 1, alone: some(web01), can_boot: true, strangers: DAY.strangers },
      { [LOADERS]: loadersOf([]), [MEDIA]: { items: [systemOf(1, "Debian 13")] } },
    );
    expect(lead(page)).toBe("All is ready. Start a machine from the network, and it installs itself.");
    expect(lit(page)).toBe(4);
    expect(buttons(page)).toEqual([]);
    expect(titles(page).slice(4)).toEqual(["Asked to boot", "On their own", "This server"]);
  });

  const LAST = { ...NEW, machines: 1, can_boot: true };
  it.each([
    ["admin", LAST, 0, ["Set it up"], "Netboot can tell them itself, or your DHCP server can."],
    ["operator", LAST, 0, [], "Netboot can tell them itself, or your DHCP server can. An admin does this."],
    ["viewer", NEW, 5, [], "The five small files a machine starts from. An operator does this."],
  ] as const)("says who does what comes next, where that is not %s", async (role, overview, missing, press, words) => {
    const page = await open(overview, lacking(missing), role);
    expect(buttons(page)).toEqual(press);
    expect(texts(page, ".nb-first-lit p").at(-1)).toBe(words);
  });
});

describe("what it says of this server", () => {
  const status = (more: Partial<Status>): Record<string, Answer> => ({ "GET /status": { ...STATUS, ...more } });
  const parts = async (more: Partial<Status>): Promise<string[]> => {
    const page = await open(QUIET, status(more));
    return [said(tile(page, "This server").get("header")), ...texts(page, ".nb-services li")];
  };
  const dhcp = (more: Partial<Status["dhcp"]>): Partial<Status> => ({
    dhcp: { ...STATUS.dhcp, status: "listening", ports: [67], ...more },
  });

  it("is what each part of it does", async () => {
    expect(await parts(dhcp({ mode: "server", addresses: 50, in_use: 2 }))).toEqual([
      "This server Answering",
      "DHCP server 2 of 50 in use",
      "TFTP Port 69",
      "HTTP boot Port 8080",
      "Bootloaders All 5 here",
    ]);
    expect(await parts({ https: { status: "listening", ports: [443], why: "" } })).toContain("HTTPS Port 443");
  });

  it("begins with the bootloaders when machines can’t start without them", async () => {
    const missing = { counts: { ...STATUS.counts, machines: 24 }, bootloaders: { all: 5, missing: 2 } };
    const files = loadersOf(["undionly.kpxe", "snponly.efi"]);
    const page = await open(DAY, { ...status(missing), [LOADERS]: files });
    const title = "Some machines can’t start: 2 of the 5 bootloaders are missing";
    expect(titles(page).slice(0, 3)).toEqual([title, "This server", "Installing now"]);
    expect(said(tile(page, "This server"))).toBe(
      "This server Something is missing DHCP Off TFTP Port 69 HTTP boot Port 8080 Bootloaders 2 of 5 missing",
    );
    page.server.answers["POST /media/bootloaders"] = undefined;
    page.server.answers[LOADERS] = { ...files, last: comingOf(9, "iPXE bootloaders") };
    await page.press("Get them");
    expect(said(tile(page, title).get("p"))).toBe(
      "Every machine loads one of these first, whatever it boots after. They are on their way.",
    );
    expect(tile(page, title).get("button").attributes("disabled")).toBeDefined();

    page.server.answers[LOADERS] = loadersOf([], systemOf(9, "iPXE bootloaders"));
    page.server.answers["GET /status"] = { ...STATUS, counts: missing.counts };
    vi.advanceTimersByTime(1000);
    await settled();
    expect(titles(page)[0]).toBe("Installing now");
  });

  it.each([
    [dhcp({ mode: "server" }), "DHCP server No range to give from"],
    [dhcp({ mode: "proxy" }), "DHCP Beside your server"],
    [dhcp({ mode: "proxy", status: "starting" }), "DHCP Starting"],
    [{}, "DHCP Off"],
  ])("is how it answers DHCP: %#", async (more, says) => {
    expect((await parts(more))[1]).toBe(says);
  });

  const failed = { status: "failed" as const, ports: [], why: "Something else on this server already uses port 69." };

  it("comes first when a part of it does not run, with what that means and what to do", async () => {
    const page = await open(DAY, status({ tftp: failed }), "admin");
    expect(titles(page).slice(0, 3)).toEqual([
      "Machines cannot fetch their bootloader",
      "This server",
      "Installing now",
    ]);
    expect(said(tile(page, "This server"))).toBe(
      "This server 1 of 4 is down DHCP Off TFTP Not running HTTP boot Port 8080 Bootloaders All 5 here",
    );
    const trouble = tile(page, "Machines cannot fetch their bootloader");
    expect(said(trouble.get("p"))).toBe(
      "TFTP is not running. Something else on this server already uses port 69. Machines that boot by HTTP still start, and what is installing carries on.",
    );
    expect(trouble.findAll(".btn").map((one) => one.text().trim())).toEqual([
      "Try again",
      "Change the port",
      "See the log",
    ]);
    expect(links(page, "Machines cannot fetch their bootloader")[0]).toEqual([
      "Change the port",
      "/settings/network-boot",
    ]);
  });

  it("says what it means when nothing answers machines", async () => {
    const page = await open(QUIET, status({ tftp: failed, ...dhcp({ ...failed, mode: "proxy" }) }));
    expect(titles(page)[0]).toBe("Machines cannot start from here");
    expect(said(tile(page, "This server").get("header"))).toBe("This server 2 of 4 are down");
    expect(tile(page, "Machines cannot start from here").findAll(".btn"), "for one who is no admin").toEqual([]);
  });

  it("leads to how it answers when only that does not run", async () => {
    const page = await open(QUIET, status(dhcp({ ...failed, mode: "proxy" })), "admin");
    expect(links(page, "Machines are not told where to boot")[0]).toEqual([
      "Change how it answers",
      "/settings/network-boot",
    ]);
  });
});

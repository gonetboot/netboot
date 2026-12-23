// SPDX-License-Identifier: Apache-2.0

import type { DOMWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import type { ItsFile, MachineEvent } from "@/api/types";
import {
  answersFor,
  asShown,
  at,
  BENCH01,
  card,
  CEPH02,
  DEBIAN,
  ENTRIES,
  event,
  FLEET,
  inFull,
  install,
  KIOSK,
  machine,
  MEMTEST,
  ON_SERVERS,
  RESCUE,
  ROCKY,
  said,
  second,
  SERVERS,
  texts,
  UNREAD,
  WEB,
  WEB01,
  WEB02,
  WEB03,
  WEB05,
  WEBS,
} from "@/features/machines/__tests__/fleet";
import type { Asked, GroupItIsIn, Listed, MachineInFull, Told } from "@/features/machines/api";
import { pageOf } from "@/utils/pages";
import { clock } from "@/utils/time";

const TIMERS = ["Date", "setTimeout", "clearTimeout", "setInterval", "clearInterval"] as const;
beforeEach(() => void vi.useFakeTimers({ now: new Date(at(14, 32)), toFake: [...TIMERS] }));
afterEach(() => void vi.useRealTimers());

const VIEWER = { "GET /auth": signedIn({ role: "viewer" }) };
const time = (...of: [number, number]): string => clock(new Date(at(...of))).replace(/\s/, " ");

interface Shown {
  more?: Record<string, Answer>;
  events?: MachineEvent[];
  query?: string;
}
async function open(one: MachineInFull, { more, events, query = "" }: Shown = {}): Promise<Opened> {
  return openApp(`/machines/${pageOf("machine", one).params.name}${query}`, {
    "GET /auth": signedIn({ role: "operator" }),
    "GET /machines": FLEET,
    "GET /strangers": { items: [] },
    "GET /boot-entries": { items: ENTRIES },
    ...answersFor([one], events),
    ...more,
  });
}

// become is what the server says of it from now on.
function become(page: Opened, one: MachineInFull): void {
  page.server.answers[`GET /machines/${one.id}`] = one;
}
const pass = async (ms: number): Promise<void> => {
  vi.advanceTimersByTime(ms);
  await settled();
};

const hero = (page: Opened): string[] => texts(page, "main .nb-hero-words > *");
const acts = (page: Opened, within = "main .nb-hero"): string[] =>
  texts(page, `${within} .nb-acts > :is(a, button)`).filter(Boolean);
const titles = (page: Opened): string[] => texts(page, "main h2");
const tile = (page: Opened, title: string): DOMWrapper<Element> =>
  page.app.findAll("main .card").find((one) => one.find("h2").text() === title)!;
const note = (page: Opened, title: string): string => texts(tile(page, title), "header > span").join();
const rows = (page: Opened, title: string): string[] => texts(tile(page, title), ".nb-row");
const steps = (page: Opened, title: string): string[] => texts(tile(page, title), ".nb-steps li");
const facts = (page: Opened): Record<string, string> => {
  const [names, values] = ["dt", "dd"].map((of) => texts(tile(page, "How it is set"), of));
  return Object.fromEntries(names!.map((name, i) => [name, values![i]!]));
};
const dialog = (page: Opened): DOMWrapper<Element> => page.app.find("dialog");

const group = (more: Partial<GroupItIsIn> = {}): GroupItIsIn => ({
  id: 3,
  name: "Web servers",
  paused: false,
  cmdline: "",
  others: 0,
  others_installed: 0,
  ...more,
});

describe("the page of a machine", () => {
  const LAST = install({ restarted_at: at(14, 7, 12) });

  it("says how it is doing, what it boots, how it is set, where it is and what it did", async () => {
    const web01 = inFull(WEB01, {
      at: at(14, 6, 41),
      comment: "Rack 1, unit 12",
      group: group({ cmdline: "console=ttyS0,115200" }),
      install: LAST,
      told: [{ name: "packages", value: "htop nginx", hidden: false, from: "group" }],
    });
    const page = await open(web01, {
      events: [
        event("finished", at(14, 6, 41), { system: "Debian 13", seconds: 206 }),
        event("started", at(14, 3, 15), { system: "Debian 13" }),
        event("to_install", at(13, 58), { system: "Debian 13", person: "alice" }),
        event("stopped", "2000-12-22T21:18:00Z", { detail: "It found no disk to install on." }),
        event("added", "2000-11-30T20:01:00Z", { person: "ben" }),
      ],
    });

    expect(document.title).toBe("web01 · Netboot");
    expect(hero(page)).toEqual([
      "web01Installed",
      `Debian 13 was installed on it at ${time(14, 6)}, and it boots from its own disk.`,
    ]);
    expect(acts(page)).toEqual(["Install again…", "Edit"]);
    expect(titles(page)).toEqual([
      "Its last install",
      "Next time it boots",
      "What it boots",
      "How it is set",
      "Its network",
      "What happened",
      "What its answer file is told",
    ]);

    expect(note(page, "Its last install")).toBe("Today, in 3 minutes");
    expect(steps(page, "Its last install").at(-1)).toBe(`Done: Restarted from its own disk${second(14, 7, 12)}`);

    expect(note(page, "What it boots")).toBe("As its group says");
    expect(rows(page, "What it boots")).toEqual(["Debian 13 Kernel and initrd", "debian-answers Its answer file"]);
    const leads = tile(page, "What it boots")
      .findAll("a")
      .map((row) => row.attributes("href"));
    expect(leads).toEqual(["/boot-entries/debian-13", "/templates/debian-answers"]);

    expect(facts(page)).toEqual({
      Group: "Web servers",
      Hostname: "web01.example.net",
      Stage: "Production",
      Disk: "Automatic",
      "Kernel options": "console=ttyS0,115200 from its group",
      Comment: "Rack 1, unit 12",
    });
    expect(tile(page, "How it is set").get("dd a").attributes("href")).toBe("/groups/web-servers");
    expect(tile(page, "How it is set").get("header a").attributes("href")).toBe("/machines/web01/edit");

    expect(note(page, "Its network")).toBe("Servers, 10.20.0.0/24");
    expect(rows(page, "Its network")).toEqual(["10.20.0.5 eno1, 52:54:00:4a:10:05 Primary"]);
    expect(tile(page, "Its network").get("header a").attributes("href")).toBe("/networks/servers");
    expect(tile(page, "Its network").get("[role=img]").attributes("aria-label")).toBe(
      "The addresses of Servers: web01, 6 other machines",
    );

    expect(rows(page, "What happened")).toEqual([
      `Finished installing Debian 13, in 3 minutes${time(14, 6)}`,
      `Began installing Debian 13${time(14, 3)}`,
      `Was asked to install by alice${time(13, 58)}`,
      expect.stringMatching(/^Stopped, it found no disk to install onYesterday, /),
      expect.stringMatching(/^Was added by benNov 30, /),
    ]);

    expect(note(page, "What its answer file is told")).toBe("Besides its name and its address");
    expect(texts(page, ".nb-told li")).toEqual(["packageshtop nginx Its group"]);
  });

  it("follows it from its next boot until it is installed", async () => {
    const web02 = inFull(WEB02);
    const page = await open(web02);
    expect(hero(page)).toEqual([
      "web02Next boot",
      "Restart it from the network, and it installs Debian 13. Nothing happens until then.",
    ]);
    expect(titles(page)).toEqual([
      "Its network",
      "Next time it boots",
      "What it boots",
      "How it is set",
      "What happened",
    ]);
    expect(rows(page, "What happened"), "of which nothing is known").toEqual([]);
    expect(acts(page)).toEqual(["Edit"]);

    const goes = install({ started_at: at(14, 31, 50), answered_at: null, ended_at: null, outcome: "" });
    const booting: Listed = {
      ...WEB02,
      state: "booting",
      at: goes.started_at,
      last_install: "Debian 13",
      minutes_left: 7,
    };
    become(page, inFull(booting, { install: goes }));
    await pass(5_000);
    expect(titles(page).slice(0, 2)).toEqual(["Just booted", "What it boots"]);
    expect(note(page, "Just booted")).toBe(`Began at ${time(14, 31)}`);
    expect(texts(page, ".nb-two p")).toEqual(["7 min left", "Debian 13 usually takes 7 minutes here."]);
    expect(steps(page, "Just booted").at(-1)).toBe("Installs Debian 13");

    const answered = { ...goes, answered_at: at(14, 32, 20) };
    become(page, inFull({ ...booting, state: "installing", minutes_left: null }, { install: answered }));
    vi.setSystemTime(at(14, 45));
    await pass(20_000);
    expect(titles(page)[0]).toBe("Installing now");
    expect(texts(page, ".nb-two p"), "it takes longer than it should").toEqual([
      "13 min so far",
      "Debian 13 usually takes 7 minutes here.",
    ]);

    become(page, inFull({ ...WEB01, id: WEB02.id, name: "web02" }));
    await pass(5_000);
    expect(titles(page).slice(0, 2)).toEqual(["Its last install", "Next time it boots"]);
  });

  it("says so when it was sent its bootloader and got no further", async () => {
    const restart = "Restart it from the network, and it installs Debian 13. Nothing happens until then.";
    const web02 = inFull(WEB02, { bootloader_at: at(14, 31, 30), last_boot_at: at(14, 1) });
    const page = await open(web02);
    expect(hero(page)[1], "it may still ask").toBe(restart);
    vi.setSystemTime(at(14, 37));
    await pass(20_000);
    expect(hero(page)[1]).toBe(
      "It was sent its bootloader 5 minutes ago, and never asked what to boot. Its screen may say why: with Secure Boot " +
        "on, its firmware has to allow what Microsoft signs for third parties.",
    );

    become(page, { ...web02, group: { ...web02.group!, paused: true } });
    await pass(5_000);
    expect(hero(page)[1], "there is something else to do first").toContain("Network boot is off for ");
    become(page, { ...web02, last_boot_at: at(14, 31, 40) });
    await pass(5_000);
    expect(hero(page)[1], "it did ask").toBe(restart);
  });

  it("says when nobody can know how long an install takes", async () => {
    const first: Listed = { ...WEB03, usual_minutes: null, minutes_left: null, at: at(14, 31, 50) };
    const page = await open(inFull(first));
    expect(texts(page, ".nb-two p")).toEqual([
      "1 min so far",
      "None of this has ended here yet, so nobody can say how long it takes.",
    ]);
    // It is set to boot something else already, so the usual time is of that.
    become(page, inFull({ ...WEB03, last_install: "Rocky Linux 9" }));
    await pass(5_000);
    expect(texts(page, ".nb-two p")).toEqual(["3 min left"]);
  });

  it("says when its last install was, though nobody knows how long that took", async () => {
    const page = await open(
      inFull(WEB01, { install: install({ started_at: "2000-11-30T20:05:00Z", ended_at: null }) }),
    );
    expect(note(page, "Its last install")).toBe("November 30");
  });

  it("says that there is none, and when it can’t be read", async () => {
    const page = await open(inFull(WEB01), { more: { "GET /machines/5": refuse(404, "This machine is not here.") } });
    expect(texts(page, "main h1, main .nb-nothing p")).toEqual(["There is nothing here", "This machine is not here."]);
    page.server.answers["GET /machines/5"] = refuse(500, "The database is busy.");
    await pass(5_000);
    expect(texts(page, "main [role=alert]")).toEqual(["The database is busy. Try again"]);
    become(page, inFull(WEB01));
    await page.press("Try again");
    expect(hero(page)[0]).toBe("web01Installed");
  });

  it("is only looked at by a viewer", async () => {
    const page = await open(inFull(WEB01), { more: VIEWER, query: "?again" });
    expect(dialog(page).exists()).toBe(false);
    expect(texts(page, "main button")).toEqual([]);
    expect(texts(page, "main a")).toEqual([
      "Machines",
      "Debian 13 Kernel and initrd",
      "debian-answers Its answer file",
      "Web servers",
      "Open Servers",
    ]);
    expect(rows(page, "Next time it boots")).toEqual(["Starts from its own disk As it does now."]);
  });
});

describe("how a machine is set", () => {
  const of = async (one: Listed, more: Partial<MachineInFull>): Promise<Record<string, string>> =>
    facts(await open(inFull(one, more)));
  const told = (name: string, value: string, from: Told["from"] = "machine"): Told => ({
    name,
    value,
    hidden: false,
    from,
  });

  it("names its disk, and who says so", async () => {
    const kind = told("disk_type", "nvme", "group");
    expect((await of(WEB01, { told: [kind] })).Disk).toBe("Its only NVMe disk from its group");
    expect((await of(WEB01, { told: [kind, told("disk", "/dev/sda", "boot_entry")] })).Disk).toBe(
      "/dev/sda from its boot entry",
    );
    expect((await of(WEB01, { told: [told("disk", "/dev/sdb")] })).Disk).toBe("/dev/sdb");
    expect((await of(WEB01, { told: [told("disk_type", "auto", "server")] })).Disk).toBe("Automatic");
    const windows = { ...inFull(WEB01).boot_entry!, method: "wimboot" as const };
    expect((await of(WEB01, { boot_entry: windows, told: [told("windows_disk", "1")] })).Disk).toBe("Disk 1");
  });

  it("says what it has of its own, and leaves out what there is not", async () => {
    expect(await of(BENCH01, { stage: "testing", cmdline: "quiet" })).toEqual({
      Group: "None",
      Hostname: "bench01",
      Stage: "Testing",
      "Kernel options": "quiet",
    });
    const both = await of(WEB01, { group: group({ cmdline: "console=ttyS0" }), cmdline: "quiet" });
    expect(both["Kernel options"]).toBe("console=ttyS0 from its groupquiet");
    expect((await of(BENCH01, { fqdn: "", hostname: "bench" })).Hostname).toBe("bench");
    expect((await of(BENCH01, { fqdn: "" })).Hostname).toBe("bench01");
  });

  it("lists what its answer file is told, and no secrets", async () => {
    const page = await open(
      inFull(WEB01, {
        told: [
          told("domain", "", "server"),
          told("post_install", "reboot\nnow", "boot_entry"),
          told("root_authorized_keys", "ssh-ed25519 A alice\nssh-ed25519 B ben\nssh-ed25519 C carla\n", "server"),
          { name: "root_password", value: "", hidden: true, from: "group" },
          told("timezone", "Europe/Berlin"),
        ],
      }),
    );
    expect(texts(page, ".nb-told li")).toEqual([
      "domain This server",
      "post_install2 lines Its boot entry",
      "root_authorized_keys3 keys This server",
      "root_passwordNot shown Its group",
      "timezoneEurope/Berlin This machine",
    ]);
  });
});

describe("where a machine is", () => {
  it("is not known for one that takes whatever address it is given", async () => {
    const page = await open(inFull(BENCH01));
    expect(note(page, "Its network")).toBe("From DHCP");
    expect(rows(page, "Its network")).toEqual(["eth0 52:54:00:4a:10:01, takes whatever address it is given"]);
    expect(page.server.asked).not.toHaveBeenCalledWith("GET /networks/1");
  });

  it("names every interface, first the one that it boots over", async () => {
    const page = await open(
      inFull(WEB01, {
        interfaces: [
          card({
            name: "bmc",
            mac: "",
            address: "10.20.8.21",
            primary: false,
            network: { id: 2, name: "Storage", subnet: "10.20.8.0/24" },
          }),
          card({ address: "10.20.0.5", vlan: 20, ipv6_address: "2001:db8::5", network: ON_SERVERS }),
          card({ name: "eno2", address: "10.20.0.105", primary: false, network: ON_SERVERS }),
          card({ name: "eno3", mac: "", primary: false }),
        ],
      }),
    );
    expect(rows(page, "Its network")).toEqual([
      "10.20.0.5 eno1, 52:54:00:4a:10:0b, VLAN 20, 2001:db8::5 Primary",
      "10.20.8.21 bmc, no MAC yet, on Storage",
      "10.20.0.105 eno2, 52:54:00:4a:10:0b",
      "eno3 no MAC yet, takes whatever address it is given",
    ]);
  });

  it("has no map where nobody has said anything of its network, and when that can’t be read", async () => {
    const lost = await open(inFull(WEB01, { interfaces: [card({ address: "10.99.0.5" })] }));
    expect(note(lost, "Its network")).toBe("On none of the networks here");
    expect(tile(lost, "Its network").find("[role=img]").exists()).toBe(false);
    lost.app.unmount();
    const page = await open(inFull(WEB01), { more: { "GET /networks/1": refuse(500, "The database is busy.") } });
    expect(rows(page, "Its network")).toHaveLength(1);
    expect(tile(page, "Its network").find("[role=img]").exists()).toBe(false);
  });

  it("leads to the others on its map, which is not read as often as the rest", async () => {
    const page = await open(inFull(WEB01), { more: answersFor([inFull(WEB03)]) });
    const read = (): number => page.server.asked.mock.calls.filter(([what]) => what === "GET /networks/1").length;
    await pass(5_000);
    expect(read()).toBe(1);
    for (let i = 0; i < 5; i++) await pass(5_000);
    expect(read()).toBe(2);
    await page.app.findAll("main .nb-spot-opens").at(3)!.trigger("click");
    await settled();
    expect(SERVERS.addresses[3]!.machine!.name).toBe("web02");
    expect(page.at()).toBe("/machines/web02");
  });
});

describe("a machine that installs", () => {
  const goes = install({ started_at: at(14, 31, 50), answered_at: at(14, 32, 20), ended_at: null, outcome: "" });
  const BUSY: Listed = {
    ...WEB02,
    state: "installing",
    at: goes.started_at,
    last_install: "Debian 13",
    minutes_left: 7,
  };
  const over = (page: Opened): string[] => acts(page, "main .nb-now");

  it("starts over as soon as somebody has seen that fail", async () => {
    const page = await open(inFull(BUSY, { install: goes }), {
      more: { "POST /machines/install": { asked: 1, not_asked: [] } satisfies Asked },
    });
    expect(over(page)).toEqual(["Start over…"]);
    await tile(page, "Installing now").get(".nb-acts a").trigger("click");
    await settled();
    expect(page.at()).toBe("/machines/web02?again");
    expect(texts(dialog(page), "h2, p")).toEqual([
      "Start over on web02?",
      "The install that goes on is given up, and it installs from the start the next time it boots. " +
        "Nothing happens until you restart it from the network.",
    ]);
    expect(texts(dialog(page), "li b").at(-1)).toBe("Then it boots from its own disk");
    expect(dialog(page).text(), "it does not now").not.toContain("As it does now.");
    become(page, inFull(WEB02));
    await page.press("Start over");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/install", asShown(BUSY));
    expect(said()).toEqual([["web02 installs at its next boot.", "Restart it from the network, and it begins."]]);
    expect([page.at(), dialog(page).exists()]).toEqual(["/machines/web02", false]);
    expect(titles(page)).toContain("Next time it boots");
  });

  it("is not asked about any more once it is installed after all", async () => {
    const page = await open(inFull(BUSY, { install: goes }), { query: "?again" });
    expect(dialog(page).get("h2").text()).toBe("Start over on web02?");
    become(page, inFull({ ...WEB01, id: WEB02.id, name: "web02" }));
    await pass(5_000);
    expect([page.at(), dialog(page).exists()]).toEqual(["/machines/web02", false]);
  });

  it("is left to it by a viewer, and while network boot is off for its group", async () => {
    expect(over(await open(inFull(BUSY, { install: goes }), { more: VIEWER }))).toEqual([]);
    const off = inFull(BUSY, { install: goes, group: group({ paused: true }) });
    expect(over(await open(off))).toEqual([]);
  });
});

describe("a machine that stopped", () => {
  const stopped = (reason: string, more: Partial<MachineInFull> = {}): MachineInFull =>
    inFull({ ...CEPH02, reason }, { group: group({ id: 1, name: "Storage" }), ...more });
  const trouble = (page: Opened): string[] => texts(page, "main .nb-need :is(h2, p)");
  const NEED = "main .nb-need";

  it("says why, and what to do about it", async () => {
    const page = await open(
      stopped("It found no disk to install on.", {
        group: group({ id: 1, name: "Storage", others: 4, others_installed: 4 }),
      }),
    );
    expect(hero(page)).toEqual(["ceph02Stopped", "It stopped 26 minutes ago, and boots from its own disk."]);
    expect(trouble(page)).toEqual([
      "It found no disk to install on",
      "Look at its disk controller, or name the disk to use in its settings, and install again. " +
        "Until then it boots from its own disk. The other four in Storage installed fine.",
    ]);
    const links = page.app.findAll(`${NEED} a`).map((one) => [one.text(), one.attributes("href")]);
    expect(links).toEqual([
      ["Install again…", "/machines/ceph02?again"],
      ["Name a disk", "/machines/ceph02/edit"],
    ]);
    expect(note(page, "What it did")).toBe("Today, 3 minutes");
    expect(steps(page, "What it did").at(-1)).toBe(`Failed: Stopped installing${second(14, 6, 41)}`);
    expect(titles(page).slice(0, 3)).toEqual(["It found no disk to install on", "What it did", "Next time it boots"]);
  });

  it.each<[string, string, string[]]>([
    [
      "This machine has 2 disks it could install onto: sda (447 GB), sdb (447 GB). Say which on its page.",
      "The installer said: This machine has 2 disks it could install onto: sda (447 GB), sdb (447 GB). " +
        "Say which on its page. Until it is installed again it boots from its own disk.",
      ["Install again…", "Name a disk"],
    ],
    [
      "",
      "The installer did not say why. The screen of the machine may. " +
        "Until it is installed again it boots from its own disk.",
      ["Install again…"],
    ],
  ])("says what its installer said (%#)", async (reason, more, does) => {
    const page = await open(stopped(reason));
    expect(trouble(page)).toEqual(["It stopped installing", more]);
    expect(acts(page, NEED)).toEqual(does);
  });

  it("says so when its firmware refused to start what nobody has signed", async () => {
    const reason = "It has Secure Boot on, and refused to start Alpine Linux 3.24.";
    const refused = install({ system: "Alpine Linux 3.24", outcome: "stopped", answered_at: null });
    const page = await open(stopped(reason, { install: refused }));
    expect(hero(page)[1]).toBe("It stopped 26 minutes ago, and boots from its own disk.");
    expect(trouble(page)).toEqual([
      "It has Secure Boot on, and refused to start Alpine Linux 3.24",
      "Nobody that it trusts has signed that. Turn Secure Boot off in its firmware, or choose something else. " +
        "Until then it boots from its own disk.",
    ]);
    expect(acts(page, NEED)).toEqual(["Install again…", "Choose something else"]);
    expect(steps(page, "What it did").at(-1)).toMatch(/^Failed: Did not start Alpine Linux 3\.24/);
  });

  it("says how the others in its group are doing where nothing went wrong with them", async () => {
    const others = async (others: number, installed = others): Promise<string> => {
      const page = await open(stopped("", { group: group({ others, others_installed: installed }) }));
      return trouble(page)[1]!.split("its own disk.")[1]!.trim();
    };
    expect(await others(1)).toBe("The other one in Web servers installed fine.");
    expect(await others(10)).toBe("The other ten in Web servers installed fine.");
    expect(await others(1200)).toBe("The other 1,200 in Web servers installed fine.");
    expect(await others(4, 3)).toBe("");
  });

  it("may have finished all the same when it came back before it had said so", async () => {
    const back = stopped("It asked to boot again before its installer had said that it was done.", {
      install: install({ outcome: "stopped", restarted_at: at(14, 6, 41) }),
    });
    const page = await open(back, { more: { "POST /machines/3/did-finish": undefined } });
    expect(trouble(page)).toEqual([
      "It asked to boot again before its installer had said that it was done",
      "If it did finish, say so. Until it is installed again it boots from its own disk.",
    ]);
    expect(acts(page, NEED)).toEqual(["Install again…", "It did finish"]);
    become(page, inFull({ ...WEB01, id: 3, name: "ceph02" }));
    page.app.findAll<HTMLElement>(`${NEED} button`)[0]!.element.focus();
    await page.press("It did finish");
    expect(said()).toEqual([["ceph02 counts as installed.", "It boots from its own disk."]]);
    expect(hero(page)[0]).toBe("ceph02Installed");
    expect(document.activeElement, "the button went, and the keyboard goes on").toBe(page.app.get("#main").element);

    page.app.unmount();
    setActivePinia(createPinia());
    const viewer = await open(back, { more: VIEWER });
    expect(trouble(viewer)[1]).toBe("Until it is installed again it boots from its own disk.");
    expect(acts(viewer, NEED)).toEqual([]);
  });

  it("can be started with what it is set to boot by now", async () => {
    const { boot_entry } = inFull(BENCH01);
    const other = { ...CEPH02, boot_entry_id: MEMTEST.id, icon: "memory", system: "Memtest86+ 7", installs: false };
    const page = await open(inFull(other, { boot_entry }), {
      more: { "POST /machines/start": { asked: 1, not_asked: [] } },
    });
    become(page, inFull({ ...BENCH01, id: 3, name: "ceph02", state: "ready" }));
    await page.press("Boot Memtest86+ 7 once");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/start", asShown(other));
    expect(hero(page)[0]).toBe("ceph02Next boot");
  });

  it("can’t be installed again while network boot is off for its group", async () => {
    const page = await open(stopped("", { group: group({ id: 1, name: "Storage", paused: true }) }));
    expect(trouble(page)[1]).toMatch(/own disk\. Network boot is off for Storage\.$/);
    expect(acts(page, NEED)).toEqual([]);
    expect(rows(page, "Next time it boots")).toEqual(["Starts from its own disk Network boot is off for Storage."]);
  });
});

describe("a machine of which nothing was heard for long", () => {
  const SILENT: Listed = { ...WEB03, state: "silent", at: at(11, 20), minutes_left: null };
  const goes = install({ started_at: at(11, 20), answered_at: at(11, 21), ended_at: null, outcome: "" });
  const WORDS =
    `It began installing at ${time(11, 20)}, and has not reported back. ` +
    "It may have lost its power, or be waiting at a question on its screen.";

  it("may have finished, or is installed again", async () => {
    const page = await open(inFull(SILENT, { install: goes }), {
      more: { "POST /machines/7/did-finish": refuse(409, "web03 has no install that could have finished.") },
    });
    expect(hero(page)[1]).toBe(`It began installing at ${time(11, 20)}, and has not reported back.`);
    expect(note(page, "No word for 3 hours")).toBe("It usually takes 7 minutes");
    expect(texts(page, ".nb-two p")).toEqual([`${WORDS} If it did finish, say so, and it boots from its own disk.`]);
    expect(acts(page, "main .nb-warn")).toEqual(["It did finish", "Install again…"]);
    expect(steps(page, "No word for 3 hours").at(-1)).toBe("Nothing since3 hours");
    expect(texts(tile(page, "Next time it boots"), "label")).toEqual([
      "Starts from its own diskIts installer does not begin a second time.",
      "Installs Debian 13Over everything on its disk, once. Then its own disk again.",
    ]);
    await page.press("It did finish");
    expect(said()).toEqual([["That did not work.", "web03 has no install that could have finished."]]);
  });

  it("can be started with what it is set to boot by now, unless network boot is off for its group", async () => {
    const other = { ...SILENT, boot_entry_id: MEMTEST.id, icon: "memory", system: "Memtest86+ 7", installs: false };
    const page = await open(inFull(other, { install: goes }), {
      more: { "POST /machines/start": { asked: 1, not_asked: [] } },
    });
    expect(note(page, "No word for 3 hours"), "how long this takes is not known").toBe("");
    expect(acts(page, "main .nb-warn")).toEqual(["It did finish", "Boot Memtest86+ 7 once"]);
    become(page, inFull(other, { install: goes, group: group({ paused: true }) }));
    await page.press("Boot Memtest86+ 7 once");
    expect(acts(page, "main .nb-warn")).toEqual(["It did finish"]);
  });

  const early = inFull(
    { ...SILENT, reason: "It has not asked for its answer file.", usual_minutes: null },
    { install: { ...goes, answered_at: null } },
  );

  it("can’t have finished when it never asked for its answer file", async () => {
    const said = `It got its boot script at ${time(11, 20)}, and has not asked for its answer file.`;
    const page = await open(early);
    expect(hero(page)[1]).toBe(said);
    expect(note(page, "No word for 3 hours")).toBe("");
    expect(texts(page, ".nb-two p")).toEqual([
      `${said} It may have lost its power, or be waiting at a question on its screen.`,
    ]);
    expect(acts(page, "main .nb-warn")).toEqual(["Install again…"]);
    expect(steps(page, "No word for 3 hours").at(-1)).toBe("Nothing since3 hours");
  });

  it("begins again then, for nothing is on its disk yet", async () => {
    const page = await open(early, { more: VIEWER });
    expect(texts(page, "main .nb-warn button")).toEqual([]);
    expect(rows(page, "Next time it boots")).toEqual([
      "Installs Debian 13 Over everything on its disk, once. Then its own disk again.",
    ]);
  });
});

describe("a machine that can’t boot", () => {
  const CANNOT = machine("bench02", null, RESCUE, "cannot_boot");

  it("says what is missing, and leads to where that is put right", async () => {
    const page = await open(inFull(CANNOT));
    expect(texts(page, "main .nb-need :is(h2, p)")).toEqual([
      "There is nothing it could start",
      "It boots into Rescue shell, and that entry has no kernel yet. " +
        "Give the entry one, or choose something else for this machine.",
    ]);
    const links = page.app.findAll("main .nb-need a").map((one) => [one.text(), one.attributes("href")]);
    expect(links).toEqual([
      ["Open the boot entry", "/boot-entries/rescue-shell"],
      ["Choose something else", "/machines/bench02/edit"],
    ]);
    expect(titles(page)).not.toContain("Next time it boots");
    expect(note(page, "What it boots")).toBe("Its own choice");
    become(page, inFull({ ...CANNOT, lacks: ["boot.sdi", "boot.wim"] }));
    await pass(5_000);
    expect(texts(page, "main .nb-need p")[0]).toMatch(/still needs boot\.sdi and boot\.wim\. Give the entry those, or/);
  });
});

describe("a machine whose installer can’t read its answer file", () => {
  const having = (from: ItsFile["from"], more: Partial<MachineInFull> = {}): MachineInFull =>
    inFull(
      machine("web11", WEB, ROCKY, "cannot_boot", { template: { ...WEBS, from, wrong: UNREAD }, reason: UNREAD }),
      more,
    );

  it.each<[ItsFile["from"], string, string[]]>([
    [
      "group",
      "Its group has that one for all in it. Choose another one there, or one for this machine alone.",
      ["Open its group at /groups/web-servers", "Choose one for it at EDIT"],
    ],
    [
      "boot_entry",
      "Its boot entry comes with it. Choose another one there, or one for this machine alone.",
      ["Open the boot entry at /boot-entries/rocky-linux-9", "Choose one for it at EDIT"],
    ],
    ["machine", "Choose another one, and it installs at its next boot.", ["Choose another answer file at EDIT"]],
  ])("says so, and leads to where that was chosen (%s)", async (from, what, leads) => {
    const one = having(from);
    const page = await open(one);
    expect(hero(page)).toEqual(["web11Can’t boot", "Until it has another answer file, it goes to its own disk."]);
    expect(texts(page, "main .nb-need :is(h2, p)")).toEqual([
      "Its installer can’t read its answer file",
      `${UNREAD} ${what}`,
    ]);
    expect(page.app.findAll("main .nb-need a").map((link) => `${link.text()} at ${link.attributes("href")}`)).toEqual(
      leads.map((lead) => lead.replace("EDIT", `/machines/${one.name}/edit`)),
    );
    expect(tile(page, "What it boots").find(".nb-sheet.nb-of-debian").exists(), "it is no file for Rocky").toBe(true);
  });

  it("only talks about it to a viewer, and says when network boot is off as well", async () => {
    const page = await open(having("group", { group: group({ paused: true }) }), { more: VIEWER });
    expect(hero(page)[1]).toBe(
      "Until it has another answer file, it goes to its own disk. Network boot is off for Web servers.",
    );
    expect(page.app.findAll("main .nb-need :is(a, button)")).toEqual([]);
  });
});

describe("a machine that has nothing to boot", () => {
  const PATCH = `PATCH /machines/${KIOSK.id}`;
  const given = (boots: typeof DEBIAN, more: Partial<Listed> = {}, its = group()): MachineInFull =>
    inFull(
      { ...KIOSK, boot_entry_id: boots.id, system: boots.name, installs: boots.installs, ...more },
      { group: its },
    );

  it("is given something, and boots that next", async () => {
    const page = await open(inFull(KIOSK), { more: { [PATCH]: given(DEBIAN, { state: "ready" }) } });
    expect(titles(page)).toEqual(["It has nothing to boot yet", "How it is set", "Its network", "What happened"]);
    expect(texts(page, "main .nb-pick")).toEqual([
      "Nothing yet",
      "Debian 13",
      "Memtest86+ 7",
      "Rescue shellIncomplete",
      "Rocky Linux 9",
    ]);
    const use = page.app.get<HTMLButtonElement>("main form button");
    expect(use.element.disabled).toBe(true);
    await page.app.get("main input[value='1']").setValue();
    become(page, given(DEBIAN, { state: "ready" }));
    await page.press("Use it");
    expect(page.server.asked).toHaveBeenCalledWith(PATCH, { boot_entry_id: 1 });
    expect(said()).toEqual([
      ["kiosk-lobby installs Debian 13 at its next boot.", "Restart it from the network, and it begins."],
    ]);
    expect(hero(page)[0]).toBe("kiosk-lobbyNext boot");
  });

  it.each<[MachineInFull, string, string]>([
    [
      given(MEMTEST, { state: "ready" }),
      "kiosk-lobby starts Memtest86+ 7 at its next boot.",
      "Restart it from the network, and it begins.",
    ],
    [
      given(RESCUE, { state: "cannot_boot", lacks: ["kernel"] }),
      "kiosk-lobby is set to boot Rescue shell.",
      "Rescue shell has no kernel yet.",
    ],
    [
      given(DEBIAN, { state: "own_disk" }, group({ paused: true })),
      "kiosk-lobby is set to boot Debian 13.",
      "Network boot is off for Web servers.",
    ],
  ])("is told what comes of what it is given (%#)", async (then, words, more) => {
    const page = await open(inFull(KIOSK), { more: { [PATCH]: then } });
    await page.app.get("main input[value='1']").setValue();
    await page.press("Use it");
    expect(said()).toEqual([[words, more]]);
  });

  it("stays as it is when that is refused", async () => {
    const page = await open(inFull(KIOSK), {
      more: {
        [PATCH]: refuse(422, "Something is wrong.", { fields: { boot_entry_id: "This boot entry is not here." } }),
      },
    });
    await page.app.get("main input[value='1']").setValue();
    page.server.answers["GET /boot-entries"] = { items: [MEMTEST] };
    await page.press("Use it");
    expect(texts(page, "main .invalid-feedback")).toEqual(["This boot entry is not here."]);
    expect(texts(page, "main .nb-pick")).toEqual(["Nothing yet", "Memtest86+ 7"]);
    page.server.answers[PATCH] = refuse(500, "The database is busy.");
    await page.press("Use it");
    expect(texts(page, "main .invalid-feedback")).toEqual(["The database is busy."]);
  });

  it("is only talked about to a viewer", async () => {
    const page = await open(inFull(KIOSK), { more: VIEWER });
    expect(texts(tile(page, "It has nothing to boot yet"), "p")).toEqual([
      "Nobody has picked what it should install or start. Until then Netboot sends it to its own disk.",
    ]);
    expect(page.server.asked).not.toHaveBeenCalledWith("GET /boot-entries");
  });
});

describe("the next boot of a machine", () => {
  const TILE = "Next time it boots";
  const choices = (page: Opened): string[] => texts(tile(page, TILE), "label");
  const chosen = (page: Opened): string =>
    tile(page, TILE)
      .findAll("label")
      .find((one) => one.find<HTMLInputElement>("input").element.checked)!
      .get("b")
      .text();
  const choose = async (page: Opened, name: string): Promise<void> => {
    const found = tile(page, TILE)
      .findAll("label")
      .find((one) => one.get("b").text() === name)!;
    await found.get("input").setValue();
    await settled();
  };

  it("installs what it is set to once somebody has read what that does", async () => {
    const asked: Asked = { asked: 1, not_asked: [] };
    const page = await open(inFull(WEB01), { more: { "POST /machines/install": asked } });
    expect(choices(page)).toEqual([
      "Starts from its own diskAs it does now.",
      "Installs Debian 13Over everything on its disk, once. Then its own disk again.",
    ]);
    await choose(page, "Installs Debian 13");
    expect(page.at()).toBe("/machines/web01?again");
    expect(dialog(page).get("h2").text()).toBe("Install web01 again?");
    expect(chosen(page)).toBe("Installs Debian 13");
    await page.press("Cancel");
    expect([page.at(), chosen(page)]).toEqual(["/machines/web01", "Starts from its own disk"]);
    expect(page.server.asked).not.toHaveBeenCalledWith("POST /machines/install", expect.anything());

    await choose(page, "Installs Debian 13");
    become(page, inFull({ ...WEB01, state: "ready" }));
    await page.press("Install again");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/install", asShown(WEB01));
    expect(said()).toEqual([["web01 installs at its next boot.", "Restart it from the network, and it begins."]]);
    expect([page.at(), dialog(page).exists(), chosen(page)]).toEqual(["/machines/web01", false, "Installs Debian 13"]);
    expect(choices(page)[0]).toBe("Starts from its own diskNothing is installed.");
  });

  it("is its own disk at one press, or what only starts", async () => {
    const page = await open(inFull({ ...BENCH01, state: "ready" }), {
      more: { "POST /machines/own-disk": undefined, "POST /machines/start": { asked: 1, not_asked: [] } },
    });
    expect(choices(page)[1]).toBe("Boots Memtest86+ 7Once, and its own disk after that.");
    become(page, inFull(BENCH01));
    await choose(page, "Starts from its own disk");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/own-disk", { ids: [1] });
    expect(chosen(page)).toBe("Starts from its own disk");
    become(page, inFull({ ...BENCH01, state: "ready" }));
    await choose(page, "Boots Memtest86+ 7");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/start", asShown(BENCH01));
    expect(chosen(page)).toBe("Boots Memtest86+ 7");
    expect(said().map(([words]) => words)).toEqual([
      "bench01 boots from its own disk.",
      "bench01 starts Memtest86+ 7 at its next boot.",
    ]);
  });

  it("stays what it is when the server says no", async () => {
    const page = await open(inFull(WEB02), {
      more: { "POST /machines/own-disk": refuse(500, "The database is busy.") },
    });
    await choose(page, "Starts from its own disk");
    expect(chosen(page)).toBe("Installs Debian 13");
    expect(said()).toEqual([["That did not work.", "The database is busy."]]);
  });

  it("is not taken back by what is read in the meantime", async () => {
    let answer = (): void => undefined;
    const page = await open(inFull(WEB02), {
      more: { "POST /machines/own-disk": () => new Promise<void>((resolve) => (answer = resolve)) },
    });
    page.server.answers["GET /health"] = { status: "ok", version: "v1.0.0" }; // it is there, and only slow
    await choose(page, "Starts from its own disk");
    await pass(5_000);
    expect(chosen(page)).toBe("Starts from its own disk");
    become(page, inFull({ ...WEB02, state: "own_disk" }));
    answer();
    await settled();
    expect(hero(page)[0]).toBe("web02Own disk");
  });

  it("says why it can’t be anything else", async () => {
    const page = await open(inFull({ ...BENCH01, boot_entry_id: 4, system: "Rescue shell" }));
    expect(rows(page, TILE)).toEqual(["Starts from its own disk Rescue shell is not finished, and can’t be started."]);
  });

  it("is still to come for one that was asked before network boot was switched off", async () => {
    const off = { group: group({ paused: true }), next_boot: "system" as const };
    const page = await open(inFull({ ...WEB02, state: "own_disk" }, off), {
      more: { "POST /machines/own-disk": undefined },
    });
    expect(hero(page)[1]).toBe(
      "Network boot is off for Web servers. Until it is switched on, Netboot sends it to its own disk.",
    );
    expect(choices(page)[1]).toBe("Installs Debian 13Once network boot is on again for Web servers.");
    expect(chosen(page)).toBe("Installs Debian 13");
    become(page, inFull({ ...WEB02, state: "own_disk" }, { group: off.group }));
    await choose(page, "Starts from its own disk");
    expect(rows(page, TILE)).toEqual(["Starts from its own disk Network boot is off for Web servers."]);

    page.app.unmount();
    setActivePinia(createPinia());
    const viewer = await open(inFull({ ...WEB02, state: "own_disk" }, off), { more: VIEWER });
    expect(rows(viewer, TILE)).toEqual(["Starts from its own disk Network boot is off for Web servers."]);
  });
});

describe("asking a machine to install, from elsewhere", () => {
  const query = "?again";

  it("opens the page with what that does", async () => {
    const page = await open(inFull(WEB01), { query });
    expect(dialog(page).get("h2").text()).toBe("Install web01 again?");
    expect(texts(dialog(page), "li b")).toEqual([
      "Everything on its disk goes",
      "It installs Debian 13",
      "About 7 minutes",
      "Then it boots from its own disk",
    ]);
  });

  it("says why nothing would come of it", async () => {
    const page = await open(inFull(KIOSK), { query });
    expect(texts(dialog(page), "h2, p")).toEqual(["Nothing would happen", "No boot entry is set."]);
    await page.press("Close");
    expect(page.at()).toBe("/machines/kiosk-lobby");
    page.app.unmount();
    const off = await open(inFull(WEB01, { group: group({ paused: true }) }), { query });
    expect(texts(dialog(off), "p")).toEqual(["Network boot is off for Web servers."]);
  });

  it.each<[string, Partial<Listed>]>([
    ["to boot something else", { ...WEB05, id: WEB01.id, name: "web01" }],
    ["to have another answer file", { template: { ...WEBS, from: "group", wrong: "" } }],
  ])("is over when it has been set %s", async (_, by) => {
    const page = await open(inFull(WEB01), { query });
    expect(dialog(page).exists()).toBe(true);
    become(page, inFull({ ...WEB01, ...by }));
    await pass(5_000);
    expect([page.at(), dialog(page).exists()]).toEqual(["/machines/web01", false]);
    become(page, inFull(WEB01));
    await pass(5_000);
    expect(dialog(page).exists()).toBe(false);
  });
});

describe("the page of a machine that changes by itself", () => {
  const LINK = "main .nb-hero .nb-acts a";
  const again = (page: Opened): boolean => acts(page).includes("Install again…");

  it("moves nothing that somebody is about to press", async () => {
    const page = await open(inFull(WEB01));
    become(page, inFull({ ...WEB01, state: "ready" }));
    await pass(4_500);
    await page.app.get(LINK).trigger("pointermove");
    await pass(500);
    expect(again(page), "the pointer has just come to it").toBe(true);
    await pass(600);
    expect(again(page)).toBe(false);

    become(page, inFull(WEB01));
    await page.app.get("main h1").trigger("pointermove");
    await pass(4_500);
    expect(again(page), "there is nothing to press").toBe(true);
  });

  it("goes on with what moves nothing", async () => {
    const page = await open(inFull(WEB03));
    become(page, inFull({ ...WEB03, minutes_left: 2 }));
    await pass(4_900);
    await page.app.get(LINK).trigger("focusin");
    await pass(100);
    expect(texts(page, ".nb-big")).toEqual(["2 min left"]);
  });

  it("forgets what it waits for when somebody leaves", async () => {
    const page = await open(inFull(WEB01));
    become(page, inFull({ ...WEB01, state: "ready" }));
    await pass(4_900);
    await page.app.get(LINK).trigger("pointerdown");
    await pass(100);
    await page.router.push("/machines");
    await settled();
    await pass(1_000);
    expect(texts(page, "main h1")).toEqual(["Machines"]);
  });
});

describe("what a machine is sent", () => {
  const SENT = {
    [`GET /machines/${WEB01.id}/preview`]: {
      script: { text: "#!ipxe\nboot", error: "" },
      answers: { text: "d-i mirror/country string manual", error: "" },
    },
  };
  const close = async (page: Opened): Promise<void> => {
    await page.app.get("dialog .btn-close, dialog [aria-label=Close]").trigger("click");
    await settled();
  };

  it("can be read from the menu, and beside its answer file", async () => {
    const page = await open(inFull(WEB01), { more: SENT });
    await tile(page, "What it boots").get("button").trigger("click");
    await settled();
    expect(dialog(page).get("h2").text()).toBe("What web01 is sent");
    expect(dialog(page).text()).toContain("#!ipxe");
    await close(page);
    expect(dialog(page).exists()).toBe(false);
    expect(texts(page, "main .dropdown-item")).toEqual(["Make a copy…", "See what it is sent", "Delete…"]);
    await page.app.findAll("main .dropdown-item")[1]!.trigger("click");
    await settled();
    expect(dialog(page).get("h2").text()).toBe("What web01 is sent");
  });

  it("is not offered beside something that is not finished, or that has no answer file", async () => {
    const page = await open(inFull(BENCH01));
    expect(tile(page, "What it boots").find("button").exists()).toBe(false);
    const { boot_entry, template } = inFull(WEB01);
    become(page, inFull(BENCH01, { boot_entry: { ...boot_entry!, lacks: ["kernel"] }, template }));
    await pass(5_000);
    expect(rows(page, "What it boots")).toHaveLength(2);
    expect(tile(page, "What it boots").find("button").exists()).toBe(false);
  });
});

describe("deleting a machine", () => {
  const press = async (page: Opened): Promise<void> => {
    await page.app.findAll("main .dropdown-item").at(-1)!.trigger("click");
    await settled();
  };

  it("leads back to the others", async () => {
    const page = await open(inFull(WEB01), { more: { "POST /machines/delete": undefined } });
    await press(page);
    expect(dialog(page).get("h2").text()).toBe("Delete web01?");
    expect(texts(dialog(page), "li")).toContain("Its address is free again10.20.0.5, on Servers.");
    await page.press("Delete");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/delete", { ids: [5] });
    expect([page.at(), said()]).toEqual(["/machines", [["web01 is deleted."]]]);
  });

  it("is not done when somebody thinks better of it, or it does not work", async () => {
    const page = await open(inFull(BENCH01), {
      more: { "POST /machines/delete": refuse(500, "The database is busy.") },
    });
    await press(page);
    expect(dialog(page).text()).not.toContain("address");
    await page.press("Delete");
    expect(dialog(page).text()).toContain("The database is busy.");
    await page.press("Cancel");
    expect([page.at(), dialog(page).exists()]).toEqual(["/machines/bench01", false]);
  });
});

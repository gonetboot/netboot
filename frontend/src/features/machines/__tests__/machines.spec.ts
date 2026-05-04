// SPDX-License-Identifier: Apache-2.0

import type { DOMWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { machineOf } from "@/__tests__/fleet";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import type { BootEntry } from "@/api/types";
import type { State } from "@/content/states";
import type { Asked, Fleet, GroupOfThem, Install, Listed, MachineInFull, Stranger } from "@/features/machines/api";
import { useToastsStore } from "@/stores/toasts";
import { clock, toTheSecond } from "@/utils/time";

const at = (hour: number, minute = 0, second = 0): string => new Date(2000, 11, 23, hour, minute, second).toISOString();
beforeEach(() => void vi.useFakeTimers({ now: new Date(at(14, 32)), toFake: ["Date", "setTimeout", "clearTimeout"] }));
afterEach(() => {
  vi.useRealTimers();
  localStorage.clear();
});

// ---- what there is on this server

const entry = (id: number, name: string, icon: string, more: Partial<BootEntry> = {}): BootEntry => ({
  id,
  name,
  slug: icon,
  description: "",
  icon,
  arch: "x86_64",
  method: "linux",
  lacks: [],
  installs: true,
  template: { id, name: `${icon}-answers` },
  usual_minutes: 7,
  machines: [],
  ...more,
});
const ONLY_STARTS = { installs: false, template: null, usual_minutes: null };
const DEBIAN = entry(1, "Debian 13", "debian");
const ROCKY = entry(2, "Rocky Linux 9", "rocky", { usual_minutes: 9 });
const MEMTEST = entry(3, "Memtest86+ 7", "memory", ONLY_STARTS);
const RESCUE = entry(4, "Rescue shell", "rescue", { ...ONLY_STARTS, lacks: ["kernel"] });

const group = (id: number, name: string, boots: BootEntry | null, more: Partial<GroupOfThem> = {}): GroupOfThem => ({
  id,
  name,
  boot_entry: boots && { id: boots.id, name: boots.name, icon: boots.icon },
  paused: false,
  ...more,
});
const STORAGE = group(1, "Storage", ROCKY);
const WEB = group(3, "Web servers", DEBIAN);
const EMPTY = group(6, "Databases", null);

let made = 0;
// A machine that boots one of them, by its own choice or its group's.
function machine(
  name: string,
  of: GroupOfThem | null,
  boots: BootEntry | null,
  state: State = "installed",
  more: Partial<Listed> = {},
): Listed {
  const id = ++made;
  const installed = !!boots?.installs && state !== "ready";
  return {
    ...machineOf(name, state, {
      id,
      group_id: of?.id ?? null,
      boot_entry_id: boots?.id ?? null,
      icon: boots?.icon ?? "",
      system: boots?.name ?? "",
      installs: !!boots?.installs,
      usual_minutes: boots?.usual_minutes ?? null,
      lacks: state === "cannot_boot" ? boots!.lacks : [],
      last_install: installed ? boots.name : "",
    }),
    installed_at: installed ? "2000-11-30T20:12:00Z" : null,
    mac: `52:54:00:4a:10:${String(id).padStart(2, "0")}`,
    address: `10.20.0.${id}`,
    ...more,
  };
}
const BENCH01 = machine("bench01", null, MEMTEST, "own_disk", { address: "" });
const CEPH01 = machine("ceph01", STORAGE, ROCKY);
const NO_DISK = "It found no disk to install on.";
const CEPH02 = machine("ceph02", STORAGE, ROCKY, "stopped", { at: at(14, 6), reason: NO_DISK });
const KIOSK = machine("kiosk-lobby", null, null, "nothing", { address: "" });
const WEB01 = machine("web01", WEB, DEBIAN);
const WEB02 = machine("web02", WEB, DEBIAN, "ready");
const WEB03 = machine("web03", WEB, DEBIAN, "installing", { at: at(14, 28), percent: 57, minutes_left: 3 });
const WEB04 = machine("web04", WEB, DEBIAN, "installed", { installed_at: at(9) });
const WEB05 = machine("web05", WEB, MEMTEST, "own_disk");
const MACHINES = [BENCH01, CEPH01, CEPH02, KIOSK, WEB01, WEB02, WEB03, WEB04, WEB05];
const FLEET: Fleet = { items: MACHINES, groups: [EMPTY, STORAGE, WEB] };

const STRANGERS: Stranger[] = [
  { mac: "9c:6b:00:1e:42:a7", address: "10.20.0.151", times: 3, first_at: at(14, 11), last_at: at(14, 30) },
  { mac: "9c:6b:00:1e:42:b1", address: "", times: 1, first_at: at(14, 26), last_at: at(14, 26) },
];

// ---- how it is opened and read

const ALL = "GET /machines";
const ASKED = "GET /strangers";

// The pages of one machine are only led to from here.
async function open(address = "/machines", more: Record<string, Answer> = {}): Promise<Opened> {
  const page = await openApp("/", {
    "GET /auth": signedIn({ role: "operator" }),
    [ALL]: FLEET,
    [ASKED]: { items: STRANGERS },
    "GET /boot-entries": { items: [DEBIAN, MEMTEST, RESCUE, ROCKY] },
    ...Object.fromEntries(MACHINES.map((one) => [`${ALL}/${one.id}`, inFull(one)])),
    ...more,
  });
  page.router.addRoute({ path: "/machines/:id", name: "machine", component: { render: () => null } });
  page.router.addRoute({ path: "/machines/:id/edit", name: "machine-edit", component: { render: () => null } });
  await page.router.push(address);
  await settled();
  return page;
}
const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
const texts = (within: Opened | DOMWrapper<Element>, of: string): string[] =>
  ("app" in within ? within.app : within).findAll(of).map((one) => plain(one.text()));
const said = (): [string, string?][] =>
  useToastsStore().items.map(({ words, more }) => (more ? [words, more] : [words]));

const tiles = (page: Opened): DOMWrapper<Element>[] => page.app.findAll("main .nb-fleet .card");
// The icons of each group, by its name.
const icons = (page: Opened): Record<string, string[]> =>
  Object.fromEntries(tiles(page).map((tile) => [tile.get("h2").text(), texts(tile, ".nb-apps > .nb-app")]));
const groups = (page: Opened): string[] => Object.keys(icons(page));
const rows = (page: Opened): string[][] =>
  page.app.findAll("main .nb-list-row").map((row) => texts(row, "[role=cell]"));

const pill = async (page: Opened, name: string): Promise<void> => {
  const found = page.app.findAll("main .nb-pills a").find((one) => one.text().endsWith(name))!;
  await found.trigger("click");
  await settled();
};
const icon = (page: Opened, name: string): DOMWrapper<HTMLElement> =>
  page.app.findAll<HTMLElement>("main .nb-app").find((one) => one.text().startsWith(name))!;
const press = async (page: Opened, name: string, more: object = {}): Promise<void> => {
  await icon(page, name).trigger("click", more);
  await settled();
};
const refresh = async (): Promise<void> => {
  vi.advanceTimersByTime(10_000);
  await settled();
};

describe("the machines", () => {
  it("stand in their groups: first where somebody is needed, then the largest", async () => {
    const page = await open();
    expect(document.title).toBe("Machines · Netboot");
    expect(icons(page)).toEqual({
      Storage: ["ceph01", "ceph02Stopped"],
      "Web servers": ["web01", "web02Next boot", "web033 min left", "web04", "web05Own disk"],
      "On their own": ["bench01Own disk", "kiosk-lobbyNothing yet"],
    });
    expect(tiles(page).map((tile) => texts(tile, "header > :not(h2)"))).toEqual([
      ["Rocky Linux 9", "Open group"],
      ["Debian 13", "Open group"],
      ["In no group"],
    ]);
    expect(tiles(page)[0]!.get("header a").attributes("href")).toBe("/groups/1");
  });

  it("have a group say when it leaves it to them, and when its network boot is off", async () => {
    const [each, off] = [group(1, "Racks", null), group(2, "Lab", DEBIAN, { paused: true })];
    const items = [machine("a", each, DEBIAN), machine("b", each, ROCKY), machine("c", off, DEBIAN)];
    const page = await open("/machines", { [ALL]: { items, groups: [each, off] } });
    expect(texts(page, "main header > span")).toEqual(["Each decides for itself", "Network boot is off"]);
  });

  it("share a row where a group has only a few, by how many they are", async () => {
    const sizes = [2, 3, 5, 4, 3, 2, 2, 1];
    const all = sizes.map((_, i) => group(i + 1, `Rack ${i}`, DEBIAN));
    const items = all.flatMap((of, i) => Array.from({ length: sizes[i]! }, (_, n) => machine(`${i}-${n}`, of, DEBIAN)));
    const page = await open("/machines", { [ALL]: { items, groups: all } });
    expect(
      tiles(page).map((tile) => [tile.findAll(".nb-app").length, /g-col-sm-(\d+)/.exec(tile.classes().join(" "))?.[1]]),
    ).toEqual([
      [5, "12"],
      [4, "7"],
      [3, "5"],
      [3, "7"],
      [2, "5"],
      [2, "6"],
      [2, "6"],
      [1, "12"],
    ]);
  });

  it("are narrowed to those that are asked for, in the address", async () => {
    const page = await open();
    expect(texts(page, "main .nb-pills a")).toEqual([
      "9All",
      "1Installing",
      "1Needs you",
      "1Next boot",
      "3Installed",
      "2Asked to boot",
    ]);
    await pill(page, "Needs you");
    expect([page.at(), icons(page)]).toEqual(["/machines?show=need", { Storage: ["ceph02Stopped"] }]);
    expect(texts(page, "main .nb-pills [aria-current]")).toEqual(["1Needs you"]);
    await pill(page, "All");
    expect([page.at(), groups(page).length]).toEqual(["/machines", 3]);
    await page.router.push("/machines?show=else");
    expect(texts(page, "main .nb-pills [aria-current]"), "nobody knows what that is").toEqual(["9All"]);
  });

  it("have the pill that is on pulled into sight, where there is no room for all of them", async () => {
    const page = await open();
    const [nav, on] = [page.app.get("main .nb-pills"), page.app.get("main .nb-pills a[href$=installed]")];
    vi.spyOn(nav.element, "getBoundingClientRect").mockReturnValue({ left: 10, right: 310, width: 300 } as DOMRect);
    vi.spyOn(on.element, "getBoundingClientRect").mockReturnValue({ left: 400, right: 480, width: 80 } as DOMRect);
    await pill(page, "Installed");
    expect(nav.element.scrollLeft, "to the middle").toBe(280);
  });

  it.each([
    ["installing", "Nothing is installing"],
    ["need", "Nothing needs you"],
    ["next", "Nothing is waiting for its next boot"],
    ["installed", "Nothing is installed yet"],
  ])("may have none that is asked for (%s)", async (part, title) => {
    const page = await open(`/machines?show=${part}`, { [ALL]: { items: [BENCH01], groups: [] } });
    expect(page.app.get(".nb-empty h2").text()).toBe(title);
    expect(texts(page, "main button"), "there is nothing to pick").toEqual(["Icons", "List"]);
  });

  it("are none at first", async () => {
    const page = await open("/machines", { [ALL]: { items: [], groups: [] }, [ASKED]: { items: [] } });
    expect(texts(page, ".nb-empty")[0]).toMatch(/^No machines yet Add one by its name and its MAC, or let it ask/);
    expect(page.app.find(".nb-pills").exists()).toBe(false);
  });

  it("can’t be shown when they can’t be read, and are when they can again", async () => {
    const page = await open("/machines", { [ALL]: refuse(500, "The database is busy.") });
    expect(page.app.get("main [role=alert]").text()).toContain("The database is busy.");
    page.server.answers[ALL] = FLEET;
    await page.press("Try again");
    expect(groups(page)).toHaveLength(3);
  });

  it("are followed, and leave their places only when there is another one", async () => {
    const page = await open();
    const items = MACHINES.map((one) => (one === WEB01 ? { ...one, state: "silent" as State } : one));
    page.server.answers[ALL] = { ...FLEET, items: items.filter((one) => one !== CEPH02) };
    await refresh();
    expect(icons(page)).toMatchObject({ Storage: ["ceph01"], "Web servers": expect.arrayContaining(["web01No word"]) });
    expect(groups(page)).toEqual(["Storage", "Web servers", "On their own"]);

    page.server.answers[ALL] = { ...FLEET, items: [...items, machine("db01", EMPTY, null, "nothing")] };
    await refresh();
    expect(groups(page)).toEqual(["Web servers", "Storage", "Databases", "On their own"]);
  });

  it("are cut short where there are very many, and none that needs somebody is hidden", async () => {
    const many = Array.from({ length: 250 }, (_, i) => machine(`web${i + 1}`, WEB, DEBIAN));
    const page = await open("/machines", {
      [ALL]: { ...FLEET, items: [...many, CEPH01, CEPH02, { ...WEB05, state: "stopped" }] },
    });
    const { "Web servers": shown, Storage } = icons(page);
    expect([shown!.length, shown![0], shown!.at(-1), Storage]).toEqual([
      24,
      "web05Stopped",
      "+228and more",
      ["ceph02Stopped", "ceph01"],
    ]);
    await page.press("+228and more");
    expect(icons(page)["Web servers"]).toHaveLength(251);
    expect(document.activeElement!.textContent, "the first that was not there").toBe("web23");
  });
});

describe("the machines as a list", () => {
  it("have those first that need somebody, and then what goes on and what is to come", async () => {
    const page = await open();
    await page.press("List");
    const heads = ["Machine", "State", "Boots into", "Address", "Group", "Installed"];
    expect(texts(page, "[role=columnheader]")).toEqual(heads);
    expect(rows(page)).toEqual([
      ["ceph0252:54:00:4a:10:03", "Stopped", "Rocky Linux 9", "10.20.0.3", "Storage", "Nov 30"],
      ["web0352:54:00:4a:10:07", "Installing3 min left", "Debian 13", "10.20.0.7", "Web servers", "Nov 30"],
      ["web0252:54:00:4a:10:06", "Next boot", "Debian 13", "10.20.0.6", "Web servers", "Never"],
      ["bench0152:54:00:4a:10:01", "Own disk", "Memtest86+ 7", "From DHCP", "None", "Never"],
      ["ceph0152:54:00:4a:10:02", "Installed", "Rocky Linux 9", "10.20.0.2", "Storage", "Nov 30"],
      ["kiosk-lobby52:54:00:4a:10:04", "Nothing yet", "Nothing yet", "From DHCP", "None", "Never"],
      ["web0152:54:00:4a:10:05", "Installed", "Debian 13", "10.20.0.5", "Web servers", "Nov 30"],
      ["web0452:54:00:4a:10:08", "Installed", "Debian 13", "10.20.0.8", "Web servers", "Today"],
      ["web0552:54:00:4a:10:09", "Own disk", "Memtest86+ 7", "10.20.0.9", "Web servers", "Never"],
    ]);
    await page.app.get(".nb-list-row a").trigger("click");
    await settled();
    expect(page.at()).toBe("/machines/3");
  });

  it("are as each person left them", async () => {
    const page = await open();
    await page.press("List");
    page.app.unmount();
    expect(rows(await open())).toHaveLength(9);
    setActivePinia(createPinia());
    const ben = await open("/machines", { "GET /auth": signedIn({ id: 2, role: "operator" }) });
    expect(rows(ben)).toEqual([]);
  });

  it("can be had where the browser remembers nothing", async () => {
    const refused = (): never => {
      throw new Error("not here");
    };
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(refused);
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(refused);
    const page = await open();
    await page.press("List");
    expect(rows(page)).toHaveLength(9);
  });

  it("begin with a hundred where there are very many", async () => {
    const many = Array.from({ length: 1200 }, (_, i) => machine(`web${i + 1}`, WEB, DEBIAN));
    const page = await open("/machines", { [ALL]: { ...FLEET, items: many } });
    await page.press("List");
    expect(rows(page)).toHaveLength(100);
    await page.press("Show all 1,200");
    expect(rows(page)).toHaveLength(1200);
    expect(document.activeElement!.textContent, "the first that was not there").toBe("web101");
  });
});

// What is asked for once a machine is opened.
function inFull(of: Listed, more: Partial<MachineInFull> = {}): Partial<MachineInFull> {
  const template = of.installs ? { id: 1, name: `${of.icon}-answers` } : null;
  return {
    ...of,
    boot_entry: { id: 1, name: of.system, method: "linux", lacks: of.lacks, template },
    install: null,
    last_boot_at: null,
    ...more,
  };
}

const second = (...time: [number, number, number?]): string => toTheSecond(new Date(at(...time)));
const INSTALL: Install = {
  system: "Rocky Linux 9",
  outcome: "stopped",
  reason: NO_DISK,
  bootloader_at: at(14, 3, 2),
  started_at: at(14, 3, 15),
  answered_at: at(14, 3, 29),
  ended_at: at(14, 6, 41),
  restarted_at: null,
};

describe("a machine that is pressed", () => {
  const panel = (page: Opened): DOMWrapper<Element> => page.app.find(".nb-open");
  const name = (page: Opened): string => (page.app.find(".nb-open").exists() ? panel(page).get("h3").text() : "");
  const did = (page: Opened): string[] => texts(panel(page), ".nb-open > div:nth-of-type(2) :is(li, p)");
  const set = (page: Opened): string[] => texts(panel(page), "dd");
  const acts = (page: Opened): string[] => texts(panel(page), ".nb-acts > *");
  const escape = async (): Promise<void> => {
    document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    await settled();
  };

  it("opens under its row, with how it is doing, what it did and how it is set", async () => {
    const page = await open("/machines", { [`${ALL}/3`]: inFull(CEPH02, { install: INSTALL }) });
    await press(page, "ceph02");
    expect(texts(panel(page), ".nb-open-who :is(h3, p)")).toEqual([
      "ceph02",
      "Stopped 26 minutes ago",
      `${NO_DISK} Until it is installed again it boots from its own disk.`,
    ]);
    expect(did(page)).toEqual([
      `Done: Got its bootloader${second(14, 3, 2)}`,
      `Done: Fetched its boot script${second(14, 3, 15)}`,
      `Done: Fetched its answer file${second(14, 3, 29)}`,
      `Failed: Stopped installing${second(14, 6, 41)}`,
    ]);
    expect(set(page)).toEqual(["Rocky Linux 9", "rocky-answers", "10.20.0.3", "52:54:00:4a:10:03", "Its own disk"]);
    expect(
      panel(page)
        .findAll(".nb-acts a")
        .map((one) => [one.text(), one.attributes("href")]),
    ).toEqual([
      ["Install again…", "/machines/3?again"],
      ["Open ceph02", "/machines/3"],
    ]);
  });

  it.each<[Listed, Partial<MachineInFull>, string[], string]>([
    [
      WEB03,
      { install: { ...INSTALL, system: "Debian 13", outcome: "", ended_at: null } },
      [
        `Done: Got its bootloader${second(14, 3, 2)}`,
        `Done: Fetched its boot script${second(14, 3, 15)}`,
        `Done: Fetched its answer file${second(14, 3, 29)}`,
        "Now: Installing Debian 133 min left",
        "Restarts from its own disk",
      ],
      "Its own disk, once done",
    ],
    [
      { ...WEB03, state: "booting" },
      { install: { ...INSTALL, system: "Debian 13", bootloader_at: null, answered_at: null, ended_at: null } },
      [
        `Done: Fetched its boot script${second(14, 3, 15)}`,
        "Fetches its answer file",
        "Installs Debian 13",
        "Restarts from its own disk",
      ],
      "Its own disk, once done",
    ],
    [
      { ...WEB03, state: "silent" },
      { install: { ...INSTALL, bootloader_at: null, started_at: at(11, 20), ended_at: null } },
      [
        `Done: Fetched its boot script${second(11, 20)}`,
        `Done: Fetched its answer file${second(14, 3, 29)}`,
        "Nothing since3 hours",
      ],
      "Its own disk",
    ],
    [
      WEB01,
      { install: { ...INSTALL, outcome: "finished", restarted_at: at(14, 7, 12) } },
      [
        `Done: Got its bootloader${second(14, 3, 2)}`,
        `Done: Fetched its boot script${second(14, 3, 15)}`,
        `Done: Fetched its answer file${second(14, 3, 29)}`,
        `Done: Installed Rocky Linux 9${second(14, 6, 41)}`,
        `Done: Restarted from its own disk${second(14, 7, 12)}`,
      ],
      "Its own disk",
    ],
    [
      WEB01,
      { install: { ...INSTALL, outcome: "finished", bootloader_at: null, answered_at: null, ended_at: null } },
      [
        `Done: Fetched its boot script${second(14, 3, 15)}`,
        "Done: Installed Rocky Linux 9",
        "Restarts from its own disk",
      ],
      "Its own disk",
    ],
    [
      CEPH02,
      { install: { ...INSTALL, answered_at: null, ended_at: INSTALL.started_at } },
      [`Done: Got its bootloader${second(14, 3, 2)}`, `Failed: Stopped installing${second(14, 3, 15)}`],
      "Its own disk",
    ],
    [CEPH02, {}, [], "Its own disk"],
    [WEB02, {}, ["It has not booted from here yet."], "Installs"],
    [{ ...WEB05, state: "ready" }, {}, ["It has not booted from here yet."], "Starts it once"],
    [BENCH01, { last_boot_at: at(14, 2) }, ["It last booted from here 30 minutes ago."], "Its own disk"],
    [
      machine("shell", null, RESCUE, "cannot_boot"),
      { last_boot_at: "2000-12-08T17:30:00Z" },
      ["It last booted from here on December 8."],
      "Nothing it can start",
    ],
    [KIOSK, {}, ["It has not booted from here yet."], "Its own disk"],
  ])("says what it did, as far as it came (%#)", async (one, more, steps, next) => {
    const page = await open("/machines", {
      [ALL]: { ...FLEET, items: [one] },
      [`${ALL}/${one.id}`]: inFull(one, more),
      "GET /boot-entries/4": undefined,
    });
    page.router.addRoute({ path: "/boot-entries/:id", name: "boot-entry", component: { render: () => null } });
    await press(page, one.name);
    expect(did(page)).toEqual(steps);
    expect(set(page).at(-1)).toBe(next);
  });

  it("closes when it is pressed again, when another one is, and with Escape", async () => {
    const page = await open();
    await press(page, "web01");
    expect([name(page), icon(page, "web01").attributes("aria-expanded")]).toEqual(["web01", "true"]);
    await press(page, "bench01");
    expect([name(page), icon(page, "web01").attributes("aria-expanded")]).toEqual(["bench01", "false"]);
    await press(page, "bench01");
    expect(name(page)).toBe("");

    await press(page, "web01");
    panel(page).get<HTMLElement>(".nb-acts a").element.focus();
    await escape();
    expect(name(page)).toBe("");
    expect(document.activeElement, "the keyboard is where it was").toBe(icon(page, "web01").element);
    await escape();
    expect(name(page)).toBe("");
  });

  it("goes with its machine, and stays with it through whatever becomes of that", async () => {
    const page = await open();
    await press(page, "web03");
    const done: Listed = { ...WEB03, state: "installed", minutes_left: null };
    page.server.answers[ALL] = { ...FLEET, items: [done] };
    page.server.answers[`${ALL}/${done.id}`] = inFull(done, { install: { ...INSTALL, outcome: "finished" } });
    await refresh();
    expect(did(page).at(-2)).toBe(`Done: Installed Rocky Linux 9${second(14, 6, 41)}`);
    page.server.answers[ALL] = { ...FLEET, items: [WEB01] };
    await refresh();
    expect(name(page)).toBe("");
  });

  it("says when what it did can’t be read, beside what is known", async () => {
    const page = await open("/machines", { [`${ALL}/5`]: refuse(500, "The database is busy.") });
    await press(page, "web01");
    expect(did(page)).toEqual(["The database is busy."]);
    expect(set(page)).toEqual(["Debian 13", "", "10.20.0.5", "52:54:00:4a:10:05", "Its own disk"]);
  });

  it("stays under the finger that pressed it, and comes into sight as far as there is room", async () => {
    const page = await open();
    const scrolled = vi.spyOn(window, "scrollBy").mockImplementation(() => undefined);
    const main = page.app.get<HTMLElement>("#main").element;
    main.style.paddingTop = "20px";
    main.style.paddingBottom = "100px";
    Object.defineProperty(window, "innerHeight", { value: 800, configurable: true });
    // The icon is at 500, and at 300 once what was open over it is gone. What opens is there from 560 on.
    let top = 500;
    const reach = { bottom: 1000 };
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
      return (this.matches(".nb-open") ? reach : { top }) as DOMRect;
    });

    await press(page, "web01");
    expect(scrolled.mock.calls).toEqual([[{ top: 300, behavior: "smooth" }]]);

    scrolled.mockClear();
    reach.bottom = 2000;
    const pressed = press(page, "bench01");
    top = 300;
    await pressed;
    expect(scrolled.mock.calls).toEqual([[0, -200], [{ top: 280, behavior: "smooth" }]]);

    scrolled.mockClear();
    reach.bottom = 700;
    await press(page, "kiosk-lobby");
    expect(scrolled, "it is all there").not.toHaveBeenCalled();
  });

  it("moves at once for whoever does not want to see things move", async () => {
    const page = await open();
    const scrolled = vi.spyOn(window, "scrollBy").mockImplementation(() => undefined);
    vi.spyOn(window, "matchMedia").mockReturnValue({ matches: true } as MediaQueryList);
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockReturnValue({ top: 500, bottom: 5000 } as DOMRect);
    await press(page, "web01");
    expect(scrolled).toHaveBeenCalledWith({ top: 500, behavior: "instant" });
  });

  it("can be told to keep its own disk", async () => {
    const page = await open("/machines", { "POST /machines/own-disk": undefined });
    await press(page, "web02");
    expect(acts(page)).toEqual(["Keep its own disk", "Open web02"]);
    page.server.answers[ALL] = { ...FLEET, items: [{ ...WEB02, state: "own_disk" }] };
    await page.press("Keep its own disk");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/own-disk", { ids: [WEB02.id] });
    expect(said()).toEqual([["web02 boots from its own disk.", "Nothing is installed on it until you ask again."]]);
    expect(acts(page)).toEqual(["Install Debian 13…", "Open web02"]);
  });

  it("starts what only starts at one press", async () => {
    const asked: Asked = { asked: 1, not_asked: [] };
    const page = await open("/machines", { "POST /machines/start": asked });
    await press(page, "bench01");
    await page.press("Boot Memtest86+ 7 once");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/start", { ids: [BENCH01.id] });
    page.server.answers["POST /machines/start"] = {
      asked: 0,
      not_asked: [{ id: 1, name: "bench01", why: "It has nothing to boot." }],
    } satisfies Asked;
    await page.press("Boot Memtest86+ 7 once");
    page.server.answers["POST /machines/start"] = refuse(500, "The database is busy.");
    await page.press("Boot Memtest86+ 7 once");
    expect(said()).toEqual([
      ["bench01 starts Memtest86+ 7 at its next boot.", "Its own disk after that."],
      ["Nothing would happen.", "It has nothing to boot."],
      ["That did not work.", "The database is busy."],
    ]);
  });

  it("can’t be asked to do anything while network boot is off for its group", async () => {
    const off = { ...WEB, paused: true };
    const items: Listed[] = [
      WEB01,
      { ...WEB02, state: "own_disk" },
      WEB03,
      machine("web09", WEB, null, "nothing", { system: "" }),
    ];
    const page = await open("/machines", {
      [ALL]: { items, groups: [off] },
      [`${ALL}/${items[3]!.id}`]: inFull(items[3]!),
    });
    const words = async (which: string): Promise<[string, string[]]> => {
      await press(page, which);
      return [texts(panel(page), ".nb-open-who > p")[0]!, acts(page)];
    };
    expect(await words("web01")).toEqual([
      "Debian 13 was installed on it on November 30, and it boots from its own disk. Network boot is off for Web servers.",
      ["Open web01"],
    ]);
    expect(await words("web02")).toEqual([
      "Network boot is off for Web servers. Until it is switched on, Netboot sends it to its own disk.",
      ["Open web02"],
    ]);
    expect((await words("web03"))[0], "what goes on is not stopped by it").toMatch(/^Installing Debian 13\. It began/);
    expect((await words("web09"))[1]).toEqual(["Choose what it boots", "Open web09"]);
  });

  it("is only looked at by a viewer", async () => {
    const page = await open("/machines", { "GET /auth": signedIn({ role: "viewer" }) });
    expect(texts(page, "main button").slice(0, 3)).toEqual(["Icons", "List", "ceph01"]);
    await press(page, "web02");
    expect(acts(page)).toEqual(["Open web02"]);
  });
});

describe("picking several machines", () => {
  const bar = (page: Opened): string => (page.app.find(".nb-bar").exists() ? page.app.get(".nb-bar p").text() : "");
  const picked = (page: Opened): string[] => texts(page, "main [aria-pressed=true]:is(.nb-app, .stretched-link)");
  const select = async (page: Opened, ...names: string[]): Promise<void> => {
    if (!bar(page)) await page.press("Select");
    for (const name of names) await press(page, name);
  };
  const all = async (page: Opened, title: string): Promise<void> => {
    const tile = tiles(page).find((one) => one.get("h2").text() === title)!;
    await tile.get("header button").trigger("click");
  };

  it("is done with a press on each, and the bar says how many they are", async () => {
    const page = await open();
    await press(page, "web01");
    await page.press("Select");
    expect([bar(page), page.app.find(".nb-open").exists()]).toEqual(["Pick some machines", false]);
    expect(texts(page, ".nb-bar button:disabled")).toEqual(["Install again…", "Boots into…", "Move…", "Delete…"]);
    await select(page, "web01", "ceph01", "web04");
    expect([bar(page), picked(page)]).toEqual(["3 picked", ["ceph01", "web01", "web04"]]);
    await select(page, "ceph01");
    expect([bar(page), picked(page)]).toEqual(["2 picked", ["web01", "web04"]]);

    await page.app.get("[aria-label='Pick nothing']").trigger("click");
    expect([bar(page), picked(page), document.activeElement!.textContent.trim()]).toEqual(["", [], "Select"]);
    await page.press("Select");
    await page.press("Done");
    expect(bar(page)).toBe("");
  });

  it("takes all up to one that is pressed with Shift, from the one before", async () => {
    const page = await open();
    await page.press("Select");
    await press(page, "web03", { shiftKey: true });
    expect(picked(page), "there is none before").toEqual(["web033 min left"]);
    await press(page, "ceph02", { shiftKey: true });
    expect(picked(page)).toEqual(["ceph02Stopped", "web01", "web02Next boot", "web033 min left"]);
    await press(page, "web01");
    await press(page, "web03", { shiftKey: true });
    expect(picked(page), "or leaves them out").toEqual(["ceph02Stopped"]);
  });

  it("takes all of a group, and leaves them again", async () => {
    const page = await open();
    await select(page, "web01");
    expect(texts(page, ".nb-fleet header button")).toEqual(["Pick all", "Pick all", "Pick all"]);
    await all(page, "Web servers");
    expect([bar(page), texts(page, ".nb-fleet header button")]).toEqual([
      "5 picked",
      ["Pick all", "Pick none", "Pick all"],
    ]);
    await all(page, "Web servers");
    expect(bar(page)).toBe("Pick some machines");
  });

  it("is done in the list as well", async () => {
    const page = await open();
    await page.press("List");
    await page.press("Select");
    await page.app.findAll(".nb-list-row button")[1]!.trigger("click");
    expect([bar(page), picked(page), texts(page, ".nb-list-row.active small")[0]]).toEqual([
      "1 picked",
      ["web03"],
      "52:54:00:4a:10:07",
    ]);
    await page.press("Pick all");
    expect(bar(page)).toBe("9 picked");
    await page.press("Pick none");
    expect(bar(page)).toBe("Pick some machines");
  });

  it("goes on while the machines are read again, and without one that is gone", async () => {
    const page = await open();
    await select(page, "web01", "ceph01");
    await refresh();
    expect(bar(page)).toBe("2 picked");
    page.server.answers[ALL] = { ...FLEET, items: MACHINES.filter((one) => one !== CEPH01) };
    await refresh();
    expect(bar(page)).toBe("1 picked");
  });

  it("counts only those that are shown", async () => {
    const page = await open();
    await select(page, "web01", "web02");
    await pill(page, "Next boot");
    expect(bar(page)).toBe("1 picked");
    await pill(page, "Needs you");
    expect(bar(page)).toBe("Pick some machines");
    await pill(page, "All");
    expect(bar(page)).toBe("2 picked");
    await pill(page, "Asked to boot");
    await pill(page, "All");
    expect(bar(page)).toBe("");
  });

  // ---- what is done with them

  const act = (page: Opened): string => page.app.get(".nb-bar button").text();
  const ask = async (page: Opened, button: string): Promise<DOMWrapper<Element>> => {
    await page.press(button);
    return page.app.find("dialog");
  };
  const will = (window: DOMWrapper<Element>): string[] =>
    window.findAll(".nb-will li").map((one) => {
      const what = one.get("b").text();
      return `${what} | ${plain(one.text()).slice(what.length)}`;
    });
  const choose = async (page: Opened, name: string): Promise<void> => {
    const choice = page.app.findAll("dialog .nb-pick").find((one) => one.get("b").text() === name)!;
    await choice.get("input").setValue();
  };
  const chosen = (page: Opened): string[] =>
    page.app
      .findAll("dialog .nb-pick")
      .filter((one) => one.get<HTMLInputElement>("input").element.checked)
      .map((one) => plain(one.text()));
  const ids = (...of: Listed[]): { ids: number[] } => ({ ids: of.map(({ id }) => id) });

  it("lets them install again, once somebody has read what that does", async () => {
    const page = await open("/machines", { "POST /machines/install": { asked: 2, not_asked: [] } satisfies Asked });
    await select(page, "web01", "ceph01");
    expect(act(page)).toBe("Install again…");
    const window = await ask(page, "Install again…");
    expect(texts(window, "h2, p")).toEqual([
      "Install 2 machines again?",
      "ceph01 and web01 install from the start the next time they boot. Nothing happens until you restart them.",
    ]);
    expect(will(window)).toEqual([
      "Everything on their disks goes | The installers use the whole disk.",
      "ceph01 installs Rocky Linux 9 | With the answer file rocky-answers.",
      "web01 installs Debian 13 | With the answer file debian-answers.",
      "About 7 to 9 minutes each | Going by the last ones here.",
      "Then they boot from their own disks | As they do now.",
    ]);
    expect(window.findAll(".nb-pictures .nb-ico")).toHaveLength(2);
    page.server.answers[ALL] = {
      ...FLEET,
      items: [
        { ...WEB01, state: "ready" },
        { ...CEPH01, state: "ready" },
      ],
    };
    await page.press("Install again");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/install", ids(CEPH01, WEB01));
    expect(said()).toEqual([["2 machines install at their next boot.", "Restart them, and it begins."]]);
    expect([bar(page), page.app.find("dialog").exists()]).toEqual(["2 picked", false]);

    page.server.answers["POST /machines/own-disk"] = undefined;
    page.server.answers[ALL] = FLEET;
    expect(act(page), "they wait for it now").toBe("Keep their own disks");
    await page.press("Keep their own disks");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/own-disk", ids(CEPH01, WEB01));
    expect(said().at(-1)).toEqual([
      "2 machines boot from their own disks.",
      "Nothing is installed on them until you ask again.",
    ]);
    expect(act(page)).toBe("Install again…");
  });

  it("speaks of one by its name, and of many by how many they are", async () => {
    const page = await open("/machines", { "POST /machines/install": { asked: 1, not_asked: [] } satisfies Asked });
    await select(page, "web01");
    const one = await ask(page, "Install again…");
    expect(texts(one, "h2, p")).toEqual([
      "Install web01 again?",
      "It installs from the start the next time it boots. Nothing happens until you restart it.",
    ]);
    expect(one.findAll(".nb-ico-lg")).toHaveLength(1);
    await page.press("Install again");
    expect(said()).toEqual([["web01 installs at its next boot.", "Restart it, and it begins."]]);

    const many = Array.from({ length: 1200 }, (_, i) => machine(`db${i + 1}`, WEB, DEBIAN));
    page.server.answers[ALL] = { ...FLEET, items: many };
    await refresh();
    await all(page, "Web servers");
    const window = await ask(page, "Install again…");
    expect(texts(window, "h2, p, .nb-pictures")).toEqual([
      "+1,195",
      "Install 1,200 machines again?",
      "db1, db2, db3 and 1,197 more install from the start the next time they boot. Nothing happens until you restart them.",
    ]);
  });

  it("names those that stay as they are, and says when nobody would do anything", async () => {
    const off = group(9, "Lab", DEBIAN, { paused: true });
    const lab = machine("lab01", off, DEBIAN);
    const page = await open("/machines", { [ALL]: { items: [...MACHINES, lab], groups: [...FLEET.groups, off] } });
    await select(page, "web02", "bench01", "kiosk", "lab01");
    expect(act(page), "none of them was ever installed that would be").toBe("Install…");
    const window = await ask(page, "Install…");
    expect(texts(window, "h2")).toEqual(["Install web02?"]);
    expect(texts(window, "p")).toEqual([
      "web02 installs from the start the next time it boots. Nothing happens until you restart it.",
    ]);
    expect(will(window).slice(-3)).toEqual([
      "lab01 stays as it is | Network boot is off for Lab.",
      "bench01 stays as it is | Memtest86+ 7 only starts, and installs nothing.",
      "kiosk-lobby stays as it is | No boot entry is set.",
    ]);
    await page.press("Cancel");
    await select(page, "web02", "bench01");
    await page.press("Install again…");
    expect(said()).toEqual([
      [
        "Nothing would happen.",
        "lab01 stays as it is. Network boot is off for Lab. kiosk-lobby stays as it is. No boot entry is set.",
      ],
    ]);
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("starts what only starts, and wipes nothing", async () => {
    const page = await open("/machines", { "POST /machines/start": { asked: 2, not_asked: [] } satisfies Asked });
    await select(page, "bench01", "web05");
    expect(act(page)).toBe("Start Memtest86+ 7…");
    const window = await ask(page, "Start Memtest86+ 7…");
    expect(texts(window, "h2, p")).toEqual([
      "Start Memtest86+ 7 on 2 machines?",
      "web05 and bench01 start it the next time they boot. Nothing happens until you restart them.",
    ]);
    await page.press("Start it");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/start", ids(WEB05, BENCH01));
  });

  it("begins again when one of them is gone", async () => {
    const gone = "One of these machines is not here any more.";
    const page = await open("/machines", { "POST /machines/install": refuse(404, gone) });
    await select(page, "web01", "web04");
    await page.press("Install again…");
    page.server.answers[ALL] = { ...FLEET, items: MACHINES.filter((one) => one !== WEB04) };
    await page.press("Install again");
    expect(page.app.get("dialog [role=alert]").text()).toBe(gone);
    expect([bar(page), page.app.get("dialog h2").text()]).toEqual(["1 picked", "Install web01 again?"]);
  });

  it("sets what they boot, which asks nothing of them", async () => {
    const page = await open("/machines", { "POST /machines/boot-entry": undefined });
    await select(page, "web01", "web04");
    const window = await ask(page, "Boots into…");
    expect(texts(window, "h2, p")).toEqual([
      "What should they boot?",
      "For web01 and web04. They install it the next time you ask them to.",
    ]);
    expect(texts(window, ".nb-pick")).toEqual([
      "As its groupDebian 13",
      "Debian 13",
      "Memtest86+ 7",
      "Rescue shellIncomplete",
      "Rocky Linux 9",
    ]);
    expect(chosen(page)).toEqual(["As its groupDebian 13"]);
    await choose(page, "Rocky Linux 9");
    await page.press("Set it for 2 machines");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/boot-entry", {
      ...ids(WEB01, WEB04),
      boot_entry_id: 2,
    });
    expect(said()).toEqual([["2 machines boot Rocky Linux 9.", "Nothing happens until you ask for it."]]);
    expect([page.app.find("dialog").exists(), bar(page)]).toEqual([false, "2 picked"]);
  });

  it("leaves what they boot as it is when somebody thinks better of it, or the server does", async () => {
    const page = await open("/machines", { "POST /machines/boot-entry": refuse(500, "The database is busy.") });
    await select(page, "web01");
    const window = await ask(page, "Boots into…");
    await page.press("Set it for web01");
    expect(texts(window, "[role=alert]")).toEqual(["The database is busy."]);
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("leaves it to their groups what they boot, or to nobody", async () => {
    const page = await open("/machines", { "POST /machines/boot-entry": undefined });
    await select(page, "web05");
    const window = await ask(page, "Boots into…");
    expect(texts(window, "h2, p")).toEqual([
      "What should web05 boot?",
      "For web05. It installs it the next time you ask it to.",
    ]);
    expect(chosen(page), "its own choice").toEqual(["Memtest86+ 7"]);
    await choose(page, "As its group");
    await page.press("Set it for web05");
    expect(page.server.asked).toHaveBeenLastCalledWith("GET /strangers");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/boot-entry", { ...ids(WEB05), boot_entry_id: null });

    await select(page, "ceph01");
    await page.press("Boots into…");
    expect(chosen(page), "they are not alike, and each has a group").toEqual(["As its groupEach as its own"]);
    await page.press("Set it for 2 machines");

    await select(page, "ceph01", "web05", "kiosk", "web02");
    await page.press("Boots into…");
    await page.press("Set it for 2 machines");
    await select(page, "web02");
    await page.press("Boots into…");
    expect(chosen(page)).toEqual(["Nothing yet"]);
    await page.press("Set it for kiosk-lobby");
    expect(said()).toEqual([
      ["web05 boots what its group does.", "Nothing happens until you ask for it."],
      ["2 machines boot what their groups do.", "Nothing happens until you ask for it."],
      ["2 machines boot what their groups do."],
      ["kiosk-lobby boots nothing.", "Nothing happens until you ask for it."],
    ]);

    page.server.answers[ALL] = { ...FLEET, items: [{ ...KIOSK, group_id: EMPTY.id }] };
    await refresh();
    await page.press("Boots into…");
    expect(chosen(page), "its group does not say either").toEqual(["As its groupNothing yet"]);
  });

  it("moves them to another group, or to none", async () => {
    const page = await open("/machines", { "POST /machines/group": undefined });
    await select(page, "web01", "web04");
    const window = await ask(page, "Move…");
    expect(texts(window, "h2, .nb-window-in > :first-child p")).toEqual([
      "Move 2 machines to a group",
      "They take what the group boots, unless they name their own.",
    ]);
    expect(texts(window, ".nb-pick")).toEqual([
      "Databases0 machines",
      "Storage2 machines",
      "Web servers5 machines",
      "No group",
      "A new one",
    ]);
    const button = (): HTMLButtonElement => window.get<HTMLButtonElement>("footer .btn-primary").element;
    expect([chosen(page), button().disabled], "they are there already").toEqual([["Web servers5 machines"], true]);
    await choose(page, "Storage");
    await page.press("Move them");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/group", { ...ids(WEB01, WEB04), group_id: 1 });

    await select(page, "web04", "bench01");
    const mixed = await ask(page, "Move…");
    expect([chosen(page), mixed.get<HTMLButtonElement>("footer .btn-primary").element.disabled]).toEqual([[], true]);
    await choose(page, "No group");
    await page.press("Move them");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/group", { ...ids(WEB01, BENCH01), group_id: null });
    expect(said()).toEqual([["2 machines are in Storage."], ["2 machines are in no group."]]);
  });

  it("leaves them where they are when somebody thinks better of it", async () => {
    const page = await open();
    await select(page, "web01");
    await page.press("Move…");
    await page.press("Cancel");
    expect([page.app.find("dialog").exists(), bar(page)]).toEqual([false, "1 picked"]);
  });

  it("moves them to a group that is not there yet", async () => {
    const taken = "There is a group called Web servers already.";
    const page = await open("/machines", {
      "POST /groups": refuse(422, `name: ${taken}`, { fields: { name: taken } }),
      "POST /machines/group": refuse(500, "The database is busy."),
    });
    await select(page, "kiosk");
    const window = await ask(page, "Move…");
    expect(texts(window, "h2, .nb-window-in > :first-child p")).toEqual([
      "Move kiosk-lobby to a group",
      "It takes what the group boots, unless it names its own.",
    ]);
    expect(chosen(page)).toEqual(["No group"]);
    await choose(page, "A new one");
    await page.fill("Name of the new group", "web servers");
    await page.press("Move it");
    expect(texts(window, "[role=alert], .invalid-feedback")).toEqual([taken]);

    page.server.answers["POST /groups"] = { id: 7, name: "Front desk" };
    await page.fill("Name of the new group", "Front desk");
    page.server.answers[ALL] = { ...FLEET, groups: [...FLEET.groups, group(7, "Front desk", null)] };
    await page.press("Move it");
    expect(texts(window, "[role=alert]")).toEqual(["The database is busy."]);
    expect(chosen(page), "that one is there now").toEqual(["Front desk0 machines"]);
    page.server.answers["POST /machines/group"] = undefined;
    await page.press("Move it");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/group", { ...ids(KIOSK), group_id: 7 });
    expect(page.server.asked.mock.calls.filter(([what]) => what === "POST /groups")).toHaveLength(2);
    expect(said()).toEqual([["kiosk-lobby is in Front desk."]]);
  });

  it("deletes them, once somebody has read what goes", async () => {
    const page = await open("/machines", { "POST /machines/delete": undefined });
    await select(page, "web01", "web03", "bench01");
    const window = await ask(page, "Delete…");
    expect(texts(window, "h2, p")).toEqual([
      "Delete 3 machines?",
      "Netboot forgets web01, web03 and bench01. The machines themselves are not touched.",
    ]);
    expect(will(window)).toEqual([
      "Their settings and their history go | This can’t be undone.",
      "Their addresses are free again | 10.20.0.5 and 10.20.0.7.",
      "web03 is installing now | That goes on by itself, and nobody hears how it ends.",
      "If they ask to boot again | They are listed under Asked to boot, as machines nobody has added.",
    ]);
    page.server.answers["POST /machines/delete"] = refuse(500, "The database is busy.");
    await page.press("Delete");
    expect(texts(window, "[role=alert]")).toEqual(["The database is busy."]);
    page.server.answers["POST /machines/delete"] = undefined;
    page.server.answers[ALL] = { ...FLEET, items: [WEB04] };
    await page.press("Delete");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/delete", ids(WEB01, WEB03, BENCH01));
    expect(said()).toEqual([["3 machines are deleted."]]);
    expect([bar(page), icons(page)]).toEqual(["", { "Web servers": ["web04"] }]);
  });

  it("says of one what goes with it", async () => {
    const page = await open("/machines", { "POST /machines/delete": undefined });
    await select(page, "web01");
    const window = await ask(page, "Delete…");
    expect(texts(window, "h2, p")).toEqual(["Delete web01?", "Netboot forgets it. The machine itself is not touched."]);
    expect(will(window)).toEqual([
      "Its settings and its history go | This can’t be undone.",
      "Its address is free again | 10.20.0.5.",
      "It keeps running | It boots from its own disk.",
      "If it asks to boot again | It is listed under Asked to boot, as a machine nobody has added.",
    ]);
    await page.press("Delete");
    expect(said()).toEqual([["web01 is deleted."]]);
  });

  it("says of several what goes on without Netboot", async () => {
    const page = await open("/machines", {
      [ALL]: { ...FLEET, items: [BENCH01, KIOSK, WEB03, { ...WEB04, state: "booting" }] },
    });
    await select(page, "bench01", "kiosk");
    expect(will(await ask(page, "Delete…")).slice(1, -1)).toEqual([
      "They keep running | They boot from their own disks.",
    ]);
    await page.press("Cancel");
    await select(page, "web03", "web04");
    expect(will(await ask(page, "Delete…"))[2]).toBe(
      "web03 and web04 are installing now | That goes on by itself, and nobody hears how it ends.",
    );
  });

  it("says when they can’t be told to keep their own disks", async () => {
    const page = await open("/machines", { "POST /machines/own-disk": refuse(500, "The database is busy.") });
    await select(page, "web02");
    await page.press("Keep its own disk");
    expect(said()).toEqual([["That did not work.", "The database is busy."]]);
  });
});

describe("machines that asked to boot, and that nobody has added", () => {
  it("are listed, with how often and when", async () => {
    const page = await open("/machines?asked");
    expect(texts(page, "main .nb-pills [aria-current]")).toEqual(["2Asked to boot"]);
    expect(texts(page, "main .nb-row-words")).toEqual([
      `9c:6b:00:1e:42:a7 Asked 3 times since ${plain(clock(new Date(at(14, 11))))}, last 2 min ago, from 10.20.0.151`,
      "9c:6b:00:1e:42:b1 Asked once, 6 min ago",
    ]);
  });

  it("are forgotten, until they ask again", async () => {
    const page = await open("/machines?asked", { "DELETE /strangers/9c:6b:00:1e:42:a7": undefined });
    page.server.answers[ASKED] = { items: [] };
    await page.press("Forget it");
    expect(page.server.asked).toHaveBeenCalledWith("DELETE /strangers/9c:6b:00:1e:42:a7");
    expect(said()).toEqual([
      ["9c:6b:00:1e:42:a7 is forgotten.", "It is listed here again when it asks to boot again."],
    ]);
    expect(page.app.get(".nb-empty h2").text()).toBe("Nobody is asking to boot");
  });

  it("stay when that does not work", async () => {
    const page = await open("/machines?asked", {
      "DELETE /strangers/9c:6b:00:1e:42:a7": refuse(500, "The database is busy."),
    });
    await page.press("Forget it");
    expect(said()).toEqual([["That did not work.", "The database is busy."]]);
    expect(texts(page, "main .nb-row-words")).toHaveLength(2);
  });

  it("give way to the others when somebody says how to show those", async () => {
    const page = await open("/machines?asked");
    await page.press("List");
    expect([page.at(), rows(page).length]).toEqual(["/machines", 9]);
  });

  it("are only looked at by a viewer", async () => {
    const page = await open("/machines?asked", { "GET /auth": signedIn({ role: "viewer" }) });
    expect(texts(page, "main button")).toEqual(["Icons", "List"]);
  });

  it("are there also when nobody has added a machine yet", async () => {
    const page = await open("/machines", { [ALL]: { items: [], groups: [] } });
    expect(texts(page, "main .nb-pills a")).toContain("2Asked to boot");
  });
});

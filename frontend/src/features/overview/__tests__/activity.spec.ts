// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { machineOf } from "@/__tests__/fleet";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import type { MachineEvent } from "@/api/types";
import type { InstallDay, Installs, Part } from "@/features/overview/api";
import type { Me } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";

const NOW = new Date(2000, 11, 23, 14, 32);
beforeEach(() => void vi.useFakeTimers({ now: NOW }));
afterEach(() => void vi.useRealTimers());

const WEB03 = machineOf("web03", "installing", { id: 3, percent: 57 });

// happened is something that did so many minutes ago.
function happened(id: number, minutes: number, more: Partial<MachineEvent> = {}): MachineEvent {
  const at = new Date(NOW.getTime() - minutes * 60_000).toISOString();
  const nothing = { mac: "", address: "10.20.0.23", system: "Debian 13", person: "", detail: "", seconds: 0 };
  return { id, at, kind: "started", machine: WEB03, ...nothing, ...more };
}
// some is so many events, from one number down.
const some = (from: number, count: number): MachineEvent[] =>
  Array.from({ length: count }, (_, i) => happened(from - i, i));

// month is 30 days, of which the last ones are as they are told.
function month(...last: Omit<InstallDay, "date">[]): Installs {
  const days = Array.from({ length: 30 }, (_, i) => {
    const on = new Date(2000, 10, 24 + i, 12);
    const date = `${on.getFullYear()}-${`${on.getMonth() + 1}`.padStart(2, "0")}-${`${on.getDate()}`.padStart(2, "0")}`;
    return { date, ...(last[i - 30 + last.length] ?? { finished: 0, stopped: 0 }) };
  });
  return { days, usual_minutes: 9 };
}

const zone = encodeURIComponent(new Intl.DateTimeFormat().resolvedOptions().timeZone);
const DAYS = `GET /installs/days?time_zone=${zone}`;
const EVENTS = "GET /events?limit=50";

async function open(address: string, answers: Record<string, Answer>, me: Partial<Me> = {}): Promise<Opened> {
  const page = await openApp("/no/such/page", { "GET /auth": signedIn(me), [DAYS]: month(), ...answers });
  const component = { render: () => null };
  for (const [name, path] of [
    ["machine", "/machines/:name"],
    ["machines", "/machines"],
  ] as const)
    page.router.addRoute({ path, name, component });
  await page.router.push(address);
  await settled();
  return page;
}
const part = (items: MachineEvent[], next: number | null = null): Part => ({ items, next });
const rows = ({ app }: Opened): string[] => app.findAll(".nb-row-words b").map((name) => name.text());
const plain = (words: string): string => words.replace(/\s+/g, " ").trim();

describe("what happened", () => {
  const ALL = part([
    happened(9, 2, { kind: "stranger", machine: null, mac: "9c:6b:00:1e:42:a7", address: "10.20.0.151" }),
    happened(8, 4),
    happened(7, 24 * 60, { kind: "finished", seconds: 420 }),
    happened(6, 5 * 24 * 60),
  ]);

  it("is told day by day, with who it was, where from and when", async () => {
    const page = await open("/activity", { [EVENTS]: ALL });
    expect(document.title).toBe("What happened · Netboot");
    expect(page.app.get(".nb-side [aria-current=page]").text(), "which it belongs to").toBe("Overview");
    expect(page.app.get("main a.nb-back").attributes("href")).toBe("/");
    const days = page.app.findAll("section:has(> .card-body > .nb-rows)");
    expect(days.map((day) => day.get("h2").text())).toEqual(["Today", "Yesterday", "Monday, December 18"]);
    expect(days[0]!.findAll(".nb-row").map((row) => plain(row.text()))).toEqual([
      expect.stringMatching(
        /^9c:6b:00:1e:42:a7 ?Asked to boot, and nobody has added it 10\.20\.0\.151 ?(2:30 PM|14:30)$/,
      ),
      expect.stringMatching(/^web03 ?Began installing Debian 13 10\.20\.0\.23 ?(2:28 PM|14:28)$/),
    ]);
    expect(page.app.findAll("a.nb-row").map((row) => row.attributes("href"))).toEqual([
      "/machines?add=asked",
      "/machines/web03",
      "/machines/web03",
      "/machines/web03",
    ]);
    expect(page.app.text(), "there is nothing before that").not.toContain("Show earlier days");
  });

  it("leads nobody to where machines are added who may not", async () => {
    const page = await open("/activity", { [EVENTS]: ALL }, { role: "viewer" });
    expect(page.app.findAll("a.nb-row")).toHaveLength(3);
  });

  it("is narrowed to a kind, which the address keeps", async () => {
    const installs = "GET /events?limit=50&kind=started&kind=finished&kind=stopped";
    const page = await open("/activity", {
      [EVENTS]: ALL,
      [installs]: part([happened(8, 4)]),
      "GET /events?limit=50&kind=stopped": part([]),
      "GET /events?limit=50&kind=stranger": part([]),
    });
    const pills = page.app.findAll(".nb-pills a");
    expect(pills.map((pill) => pill.text())).toEqual(["Everything", "Installs", "Stopped", "Asked to boot"]);
    const pick = async (n: number): Promise<string[]> => {
      await pills[n]!.trigger("click");
      await settled();
      return [page.at(), page.app.get(".nb-pills [aria-current]").text(), rows(page).join()];
    };
    expect(await pick(1)).toEqual(["/activity?show=installs", "Installs", "web03"]);
    expect(await pick(2)).toEqual(["/activity?show=stopped", "Stopped", ""]);
    expect(page.app.get(".nb-nothing h2").text()).toBe("Nothing has stopped");
    expect(await pick(3)).toEqual(["/activity?show=asked", "Asked to boot", ""]);
    expect(await pick(0)).toEqual(["/activity", "Everything", "9c:6b:00:1e:42:a7,web03,web03,web03"]);
  });

  it("is nothing on a new server, and then the page says so, and what comes first", async () => {
    const page = await open("/activity", { [EVENTS]: part([]) });
    expect(page.app.get(".nb-empty h2").text()).toBe("Nothing has happened yet");
    expect(page.app.get(".nb-empty a").attributes("href")).toBe("/machines?add");
    expect(page.app.find(".nb-bars").exists()).toBe(false);
    expect(page.app.find(".nb-pills").exists()).toBe(false);
  });

  it("tells nobody to add a machine who may not", async () => {
    const page = await open("/activity", { [EVENTS]: part([]) }, { role: "viewer" });
    expect(page.app.get(".nb-empty h2").text()).toBe("Nothing has happened yet");
    expect(page.app.find(".nb-empty a").exists()).toBe(false);
  });

  it("says why when it cannot be read", async () => {
    const page = await open("/activity", { [EVENTS]: refuse(500, "The database does not answer.") });
    expect(page.app.get("[role=alert]").text()).toContain("The database does not answer.");
    expect(page.app.find(".nb-bars").exists()).toBe(true);
  });
});

describe("what happens meanwhile", () => {
  it("is there within a few seconds", async () => {
    const page = await open("/activity", { [EVENTS]: part([]) });
    page.server.answers[EVENTS] = part(some(3, 3));
    await vi.advanceTimersByTimeAsync(10_000);
    expect(rows(page)).toHaveLength(3);
    page.server.answers[EVENTS] = part(some(60, 50), 11);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(rows(page), "of which nobody has read those in between").toHaveLength(50);
    page.server.answers[EVENTS] = part(some(61, 50), 12);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(rows(page)).toHaveLength(51);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(rows(page)).toHaveLength(51);
  });

  it("is there however much it is, also where nothing had happened before", async () => {
    const page = await open("/activity", { [EVENTS]: part([]) });
    page.server.answers[EVENTS] = part(some(80, 50), 31);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(rows(page)).toHaveLength(50);
  });
});

describe("what happened before that", () => {
  const BEFORE = (id: number): string => `GET /events?limit=50&before=${id}`;

  it("comes at the press of a button, for as long as there is any", async () => {
    const page = await open("/activity", {
      [EVENTS]: part(some(200, 50), 151),
      [BEFORE(151)]: part(some(150, 50), 101),
      [BEFORE(101)]: refuse(500, "The database does not answer."),
    });
    await page.press("Show earlier days");
    expect(rows(page)).toHaveLength(100);
    await page.press("Show earlier days");
    expect(useToastsStore().items.at(-1)?.more).toBe("The database does not answer.");
    page.server.answers[BEFORE(101)] = part(some(100, 7));
    await page.press("Show earlier days");
    expect(rows(page)).toHaveLength(107);
    expect(page.app.text()).not.toContain("Show earlier days");
  });

  it("stays while the newest is read again, with each machine as it is now", async () => {
    const page = await open("/activity", {
      [EVENTS]: part(some(200, 50), 151),
      [BEFORE(151)]: part(some(150, 50), 101),
    });
    await page.press("Show earlier days");
    const web04 = machineOf("web04", "installing", { id: 4 });
    const done = { ...WEB03, state: "installed" as const, name: "web03 now" };
    page.server.answers[EVENTS] = part(
      [happened(202, 0, { machine: web04 }), ...some(201, 49).map((event) => ({ ...event, machine: done }))],
      153,
    );
    await vi.advanceTimersByTimeAsync(10_000);
    const now = rows(page);
    expect(now).toHaveLength(102);
    expect(new Set(now)).toEqual(new Set(["web04", "web03 now"]));
  });

  it("goes when so much has happened that nobody has read all of it", async () => {
    const page = await open("/activity", {
      [EVENTS]: part(some(200, 50), 151),
      [BEFORE(151)]: part(some(150, 50), 101),
    });
    await page.press("Show earlier days");
    page.server.answers[EVENTS] = part(some(400, 50), 351);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(rows(page)).toHaveLength(50);
  });

  it("is left alone when it comes late, for something that is shown no more", async () => {
    const late = Promise.withResolvers<Part>();
    const page = await open("/activity", {
      [EVENTS]: part(some(200, 50), 151),
      [BEFORE(151)]: () => late.promise,
      "GET /events?limit=50&kind=stopped": part(some(160, 2)),
    });
    await page.press("Show earlier days");
    await page.app.findAll(".nb-pills a")[2]!.trigger("click");
    await settled();
    late.resolve(part(some(150, 50), 101));
    await settled();
    expect(rows(page)).toHaveLength(2);
  });
});

describe("the installs of the last 30 days", () => {
  it("are a bar a day with what it stands for, and figures over them", async () => {
    const page = await open("/activity", {
      [EVENTS]: part(some(5, 1)),
      [DAYS]: month({ finished: 4, stopped: 0 }, { finished: 0, stopped: 1 }, { finished: 1, stopped: 2 }),
    });
    expect(plain(page.app.get(".nb-figures").text())).toBe("5 finished3 stopped9 min to install, usually");
    const bars = page.app.findAll<HTMLElement>(".nb-bars > i");
    expect(bars).toHaveLength(30);
    expect(
      bars.slice(-4).map((bar) => [bar.element.style.getPropertyValue("--tall"), bar.attributes("data-tells")]),
    ).toEqual([
      ["0%", "Dec\u00a020: none"],
      ["100%", "Dec\u00a021: 4 installs"],
      ["0%", "Dec\u00a022: 1 stopped"],
      ["25%", "Today: 1 install, 2 stopped"],
    ]);
    expect(page.app.findAll(".nb-axis span").map((date) => plain(date.text()))).toEqual([
      "Nov 24",
      "Dec 4",
      "Dec 14",
      "Today",
    ]);
    const table = page.app.get("table");
    expect(table.findAll("tbody tr").map((row) => plain(row.text()))).toEqual(["Dec 2140", "Dec 2201", "Today12"]);
  });

  it("say nothing of how long one takes while none went well", async () => {
    const page = await open("/activity", { [EVENTS]: part(some(5, 1)), [DAYS]: { ...month(), usual_minutes: null } });
    expect(plain(page.app.get(".nb-figures").text())).toBe("0 finished0 stopped");
    expect(page.app.find("table tbody tr").exists()).toBe(false);
  });
});

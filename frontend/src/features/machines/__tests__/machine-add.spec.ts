// SPDX-License-Identifier: Apache-2.0

import type { DOMWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import {
  answersFor,
  at,
  BENCH01,
  card,
  DEBIAN,
  EMPTY,
  ENTRIES,
  FILES,
  FLEET,
  group,
  inFull,
  KIOSK,
  MACHINES,
  MEMTEST,
  ON_SERVERS,
  plain,
  RESCUE,
  said,
  SERVERS,
  STORAGE,
  STRANGERS,
  texts,
  UNREAD,
  UPLINK,
  WEB,
  WEB01,
  WEBS,
} from "@/features/machines/__tests__/fleet";
import type { MachineInFull, MachineRequest } from "@/features/machines/api";

beforeEach(() => void vi.useFakeTimers({ now: new Date(at(14, 32)), toFake: ["Date", "setTimeout", "clearTimeout"] }));
afterEach(() => void vi.useRealTimers());

const ALL = "GET /machines";
const POST = "POST /machines";
const SEVERAL = "POST /machines/several";
const FREE = "GET /networks/1/free";
const [FIRST, SECOND] = [STRANGERS[0]!.mac, STRANGERS[1]!.mac];
const MAC = "52:54:00:4a:18:0d";

async function open(address: string, more: Record<string, Answer> = {}): Promise<Opened> {
  return openApp(address, {
    "GET /auth": signedIn({ role: "operator" }),
    [ALL]: FLEET,
    "GET /strangers": { items: STRANGERS },
    "GET /boot-entries": { items: ENTRIES },
    "GET /templates": { items: FILES },
    "GET /networks": { items: [SERVERS, UPLINK] },
    ...answersFor(MACHINES.map((one) => inFull(one))),
    ...more,
  });
}

// ---- what a window has in it

const dialog = (page: Opened): DOMWrapper<Element> => page.app.find("dialog");
const isOpen = (page: Opened): boolean => dialog(page).exists();
const title = (page: Opened): string => dialog(page).get("h2").text();
const look = (page: Opened): string[] => texts(page, ".nb-look > div:last-child > *"); // at its side
const labels = (page: Opened): string[] => texts(dialog(page), ".form-label");
const wrong = (page: Opened): string[] => texts(dialog(page), ".invalid-feedback");
const above = (page: Opened): string[] => texts(dialog(page), "[role=alert]");
const beneath = (page: Opened, label: string): string => {
  const line = page.field(label).getAttribute("aria-describedby");
  return line ? plain(document.getElementById(line)!.textContent) : "";
};

const options = (page: Opened, label: string): string[] =>
  [...(page.field(label) as unknown as HTMLSelectElement).options].map(({ text }) => text);
const selected = (page: Opened, label: string): string =>
  (page.field(label) as unknown as HTMLSelectElement).selectedOptions[0]!.text;
async function choose(page: Opened, label: string, option: string): Promise<void> {
  const select = page.field(label) as unknown as HTMLSelectElement;
  select.value = [...select.options].find(({ text }) => text === option)!.value;
  select.dispatchEvent(new Event("change"));
  await settled();
}
const picks = (page: Opened): string[] => texts(dialog(page), ".nb-pick");
const picked = (page: Opened): string => texts(dialog(page), ".nb-pick:has(:checked)").join();
async function pick(page: Opened, name: string): Promise<void> {
  const found = dialog(page)
    .findAll(".nb-pick")
    .find((one) => one.text().startsWith(name))!;
  await found.get("input").setValue();
}
async function follow(page: Opened, words: string): Promise<void> {
  const found = page.app.findAll("a").find((one) => one.text() === words)!;
  await found.trigger("click");
  await settled();
}

const button = (page: Opened): DOMWrapper<HTMLButtonElement> => page.app.find("dialog [type=submit]");
const isOff = (page: Opened): boolean => button(page).element.disabled;
async function add(page: Opened): Promise<void> {
  await dialog(page).get("form").trigger("submit");
  await settled();
}
const sent = (page: Opened, to = POST): unknown => page.server.asked.mock.calls.findLast(([to_]) => to_ === to)?.[1];

const added = (id: number, name: string, address = ""): object => ({ id, name, mac: MAC, address });

describe("adding a machine", () => {
  it("takes a name, a MAC and what it boots, and shows how it will look", async () => {
    const page = await open("/machines", { [POST]: added(40, "web06") });
    await follow(page, "Add machine");
    expect(page.at()).toBe("/machines?add");
    expect(title(page)).toBe("Add a machine");
    expect(document.activeElement).toBe(page.field("Name"));
    expect(page.field("Name").placeholder, "the next one after web01 to web05").toBe("web06");
    expect(labels(page)).toEqual(["Name", "MAC address", "Boots into", "Group", "Address"]);
    expect(look(page)).toEqual(["No name yet", "Nothing to boot yet."]);
    expect(picks(page)).toEqual([
      "Nothing yet",
      "Debian 13",
      "Memtest86+ 7",
      "Rescue shellIncomplete",
      "Rocky Linux 9",
    ]);

    await page.fill("Name", "web06");
    await page.fill("MAC address", "5254.004a.180d");
    await choose(page, "Group", "Web servers");
    expect(picked(page)).toBe("As its groupDebian 13");
    expect(dialog(page).findAll(".nb-pick:has(:checked) .nb-folder .nb-ico")).toHaveLength(5);
    expect(look(page)).toEqual(["web06", "Installs at its next boot."]);
    expect(page.app.find(".nb-look .nb-of-debian.nb-ico-waiting").exists()).toBe(true);

    page.server.asked.mockClear();
    await add(page);
    expect(sent(page)).toEqual({
      name: "web06",
      group_id: 3,
      boot_entry_id: null,
      template_id: null,
      interfaces: [{ mac: "5254.004a.180d" }],
    });
    expect(said()).toEqual([["web06 is added.", "It is in Web servers, waiting for its next boot."]]);
    expect([isOpen(page), page.at()]).toEqual([false, "/machines"]);
    expect(page.server.asked, "it is among the others").toHaveBeenCalledWith(ALL);
  });

  it("waits until there is a name and a MAC, and says beside them what can’t be", async () => {
    const page = await open("/machines?add");
    expect(isOff(page)).toBe(true);
    await page.fill("Name", "WEB01");
    expect(wrong(page)).toEqual(["web01 is already a machine, in Web servers."]);
    await page.fill("Name", "bench01");
    expect(wrong(page)).toEqual(["bench01 is already a machine."]);
    await page.fill("MAC address", MAC);
    expect(isOff(page)).toBe(true);

    await page.fill("Name", "web06");
    expect([wrong(page), isOff(page)]).toEqual([[], false]);
    await page.fill("MAC address", "52:54:00:4a:18");
    expect([wrong(page), isOff(page)]).toEqual([["A MAC has six parts, and this has five."], true]);
    await page.fill("MAC address", WEB01.mac.toUpperCase());
    expect([wrong(page), isOff(page)]).toEqual([["web01 has this one."], true]);
  });

  it("can have a choice of its own", async () => {
    const page = await open("/machines?add", { [POST]: added(40, "web06") });
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    await choose(page, "Group", "Web servers");
    await pick(page, "Rescue shell");
    expect(look(page)).toEqual(["web06", "It can’t boot: Rescue shell has no kernel yet."]);
    await pick(page, "Memtest86+ 7");
    expect(look(page)).toEqual(["web06", "Starts at its next boot."]);
    await choose(page, "Group", "No group");
    expect(picked(page)).toBe("Memtest86+ 7");
    await add(page);
    expect(sent(page)).toMatchObject({ group_id: null, boot_entry_id: MEMTEST.id });
    expect(said()).toEqual([["web06 is added.", "It waits for its next boot."]]);
  });

  it("can have an answer file of its own", async () => {
    const webs = { ...WEB, template: WEBS };
    const page = await open("/machines?add", {
      [ALL]: { ...FLEET, groups: [EMPTY, STORAGE, webs] },
      "GET /boot-entries": { items: [...ENTRIES, { ...DEBIAN, id: 5, name: "Debian 12", template: null }] },
      [POST]: added(40, "web06"),
    });
    const asks = (): boolean => labels(page).includes("Answer file");
    const none = (): string => options(page, "Answer file")[0]!;
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    expect(asks(), "before it boots anything").toBe(false);
    await pick(page, "Memtest86+ 7");
    expect(asks(), "which takes none").toBe(false);
    await pick(page, "Debian 12");
    expect([look(page)[1], none()]).toEqual(["Starts at its next boot.", "None: it stops and asks"]);
    await pick(page, "Debian 13");
    expect([look(page)[1], none()]).toEqual(["Installs at its next boot.", "As its boot entry says: debian-answers"]);

    await choose(page, "Group", "Web servers");
    expect([none(), selected(page, "Answer file")]).toEqual(Array(2).fill("As its group says: web-preseed"));
    await pick(page, "Rocky Linux 9");
    expect(none(), "that of the group is for something else").toBe("As its boot entry says: rocky-answers");
    expect(dialog(page).find(".nb-sheet.nb-of-rocky").exists()).toBe(true);
    await choose(page, "Answer file", "web-preseed");
    expect(look(page)[1]).toBe(`It can’t boot: ${UNREAD}`);
    expect(wrong(page)).toEqual([`${UNREAD} Nothing is installed until that is another one.`]);
    expect(dialog(page).find(".nb-sheet.nb-of-debian").exists(), "it is no file for Rocky").toBe(true);
    expect(isOff(page), "there may be another file later").toBe(false);

    await pick(page, "Debian 12");
    expect([look(page)[1], wrong(page)]).toEqual(["Installs at its next boot.", []]);
    expect(dialog(page).findAll("a[href^='/templates']"), "nothing leads away from what is not saved").toEqual([]);
    await add(page);
    expect(sent(page)).toMatchObject({ group_id: 3, boot_entry_id: 5, template_id: WEBS.id });
  });

  it("chooses by itself while there is only one thing to boot, and no group that says something", async () => {
    const page = await open("/machines?add", { "GET /boot-entries": { items: [DEBIAN] } });
    expect(picked(page)).toBe("Debian 13");
    await choose(page, "Group", "Web servers");
    expect(picked(page)).toBe("As its groupDebian 13");
    await choose(page, "Group", "Databases");
    expect(picked(page), "which leaves it to its machines").toBe("Debian 13");
    await pick(page, "As its group");
    expect([picked(page), look(page)[1]]).toEqual(["As its groupNothing yet", "Nothing to boot yet."]);
  });

  it("says where to get something to boot while there is nothing", async () => {
    const page = await open("/machines?add", {
      "GET /boot-entries": { items: [] },
      "GET /media": { items: [] },
      [POST]: added(40, "web06"),
    });
    expect(labels(page)).toEqual(["Name", "MAC address", "Group", "Address"]);
    expect(texts(dialog(page), ".alert")).toEqual([
      "There is nothing to boot yet. You can add the machine now and choose later, or get a system first. Get a system",
    ]);
    expect(dialog(page).get(".alert a").attributes("href")).toBe("/media");
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    await add(page);
    expect(sent(page)).toMatchObject({ boot_entry_id: null });
    expect(said()).toEqual([["web06 is added.", "Nothing to boot yet."]]);
  });

  it("says so when it would not be asked to install, because its group is off", async () => {
    const off = { ...WEB, paused: true };
    const page = await open("/machines?add&group=web-servers", {
      [ALL]: { ...FLEET, groups: [EMPTY, STORAGE, off] },
      [POST]: added(40, "web06"),
    });
    const why = "It is not asked to install, as network boot is off for Web servers.";
    expect(look(page)).toEqual(["No name yet", why]);
    await pick(page, "Memtest86+ 7");
    expect(look(page)[1]).toBe("It is not asked to start, as network boot is off for Web servers.");
    await pick(page, "As its group");
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    await add(page);
    expect(sent(page)).toMatchObject({ group_id: 3 });
    expect(said()).toEqual([["web06 is added.", why]]);
    expect(page.at(), "neither is asked for any more").toBe("/machines");
  });

  it("stays open with why when it is refused", async () => {
    const taken = "Web 06 calls itself web-06 already. This one needs another name, or a hostname of its own.";
    const has = "web02 has this one.";
    const gone = "This group is not here.";
    const page = await open("/machines?add", {
      [POST]: refuse(422, `name: ${taken}`, {
        fields: { name: taken, "interfaces.0.mac": has, group_id: gone, boot_entry_id: "This boot entry is not here." },
      }),
    });
    await page.fill("Name", "web-06");
    await page.fill("MAC address", MAC);
    await add(page);
    expect(wrong(page)).toEqual([taken, has, "This boot entry is not here.", gone]);
    expect([above(page), document.activeElement === page.field("Name")]).toEqual([[], true]);

    page.server.answers[POST] = refuse(500, "The database is busy.");
    await add(page);
    expect([wrong(page), above(page)]).toEqual([[], ["The database is busy."]]);
    expect([page.field("Name").value, page.field("MAC address").value]).toEqual(["web-06", MAC]);
    await page.press("Cancel");
    expect([isOpen(page), page.at()]).toEqual([false, "/machines"]);
  });

  const NOBODY = { [ALL]: { items: [], groups: [] }, "GET /strangers": { items: [] } };

  it("is offered on a page without any", async () => {
    const page = await open("/machines", NOBODY);
    await page.app.get(".nb-empty .btn-primary").trigger("click");
    await settled();
    expect([title(page), page.field("Name").placeholder]).toEqual(["Add a machine", "web01"]);
    await page.press("Cancel");
    await follow(page, "Add several at once");
    expect([title(page), page.at()]).toEqual(["Add several at once", "/machines?add=several"]);
  });

  it("is nothing for a viewer", async () => {
    const page = await open("/machines?add", { ...NOBODY, "GET /auth": signedIn({ role: "viewer" }) });
    expect([isOpen(page), texts(page, "main a")]).toEqual([false, []]);
  });
});

describe("the address of a new machine", () => {
  const filled = async (address: string, more: Record<string, Answer> = {}): Promise<Opened> => {
    const page = await open(address, { [POST]: added(40, "web06", "10.20.0.27"), ...more });
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    return page;
  };

  it("is the next free one beside its group’s, which is shown before", async () => {
    const page = await filled("/machines?add&group=web-servers", {
      [`${FREE}?count=1&group_id=3`]: { items: ["10.20.0.26"] },
    });
    expect(options(page, "Address")).toEqual(["From DHCP", "The next free one", "One I name"]);
    expect(beneath(page, "Address")).toBe("");
    await choose(page, "Address", "The next free one");
    expect(beneath(page, "Address")).toBe("10.20.0.26");
    expect(labels(page)).not.toContain("Network");
    await add(page);
    expect(sent(page)).toMatchObject({ interfaces: [{ mac: MAC, next_free_on: 1, fixed: true }] });
    expect(said(), "somebody else was quicker").toEqual([
      ["web06 is added.", "It has 10.20.0.27. It is in Web servers, waiting for its next boot."],
    ]);
  });

  it("is on a network that somebody says where nothing tells", async () => {
    const page = await filled("/machines?add", {
      [`${FREE}?count=1`]: { items: ["10.20.0.26"] },
      "GET /networks/2/free?count=1": { items: [] },
    });
    await choose(page, "Address", "The next free one");
    expect([options(page, "Network"), beneath(page, "Address")]).toEqual([["Servers", "Uplink"], "10.20.0.26"]);
    await choose(page, "Network", "Uplink");
    expect([wrong(page), isOff(page)]).toEqual([["Uplink has no address left that is free."], true]);
    await choose(page, "Network", "Servers");
    await add(page);
    expect(sent(page)).toMatchObject({ interfaces: [{ next_free_on: 1 }] });
  });

  it("is one that somebody names, if nobody has it", async () => {
    const page = await filled("/machines?add", { [`${FREE}?after=${WEB01.address}`]: { items: ["10.20.0.26"] } });
    await choose(page, "Address", "One I name");
    expect([wrong(page), isOff(page)], "it is still to be named").toEqual([[], true]);
    expect(beneath(page, "IP address")).toBe("Netboot writes it into the installed system.");
    await page.fill("IP address", WEB01.address);
    expect([wrong(page), isOff(page)]).toEqual([["web01 has this one. The next free one is 10.20.0.26."], true]);
    await page.fill("IP address", "10.20.0.300");
    page.server.answers[POST] = refuse(422, "interfaces.0.address: no", {
      fields: { "interfaces.0.address": "An address is four numbers up to 255, such as 10.20.0.21." },
    });
    await add(page);
    expect(wrong(page)).toEqual(["An address is four numbers up to 255, such as 10.20.0.21."]);
    expect(document.activeElement).toBe(page.field("IP address"));
    page.server.answers[POST] = added(40, "web06", "10.20.0.50");
    await page.fill("IP address", "10.20.0.50");
    await add(page);
    expect(sent(page)).toMatchObject({ interfaces: [{ mac: MAC, address: "10.20.0.50", fixed: true }] });
  });

  it("can’t be the next free one where no network is known", async () => {
    const page = await open("/machines?add", { "GET /networks": { items: [] } });
    expect(options(page, "Address")).toEqual(["From DHCP", "One I name"]);
    const without = await open("/machines?add", { "GET /networks": refuse(500, "The database is busy.") });
    expect([options(without, "Address").length, wrong(without)]).toEqual([2, ["The database is busy."]]);
  });
});

describe("adding one that asked to boot", () => {
  it("has its MAC already, and says when it asked", async () => {
    const page = await open("/machines?asked", {
      [POST]: added(40, "ceph06", "10.20.0.27"),
      [`${FREE}?count=1`]: { items: ["10.20.0.27"] },
    });
    await follow(page, "Add it…");
    expect(page.at()).toBe(`/machines?asked&add=${FIRST}`);
    expect(page.field("MAC address").value).toBe(FIRST);
    expect(beneath(page, "MAC address")).toBe("Asked 2 min ago, from 10.20.0.151");
    expect(document.activeElement).toBe(page.field("Name"));
    expect(texts(page, "dialog a"), "somebody wants this one").toEqual([]);

    await choose(page, "Address", "The next free one");
    expect(labels(page), "it asked from Servers").not.toContain("Network");
    await page.fill("Name", "ceph06");
    page.server.answers["GET /strangers"] = { items: [STRANGERS[1]] };
    await add(page);
    expect(sent(page)).toMatchObject({ name: "ceph06", interfaces: [{ mac: FIRST, next_free_on: 1 }] });
    expect(page.at(), "where there may be another one").toBe("/machines?asked");
    expect(texts(page, "main .nb-row-words")).toEqual([`${SECOND} Asked once, 6 min ago`]);
  });

  it("is found by the MAC that somebody writes", async () => {
    const page = await open("/machines?add");
    await page.fill("MAC address", SECOND.toUpperCase());
    expect(beneath(page, "MAC address")).toBe("Asked 6 min ago");
  });

  it("is the same with all that asked, if that is one", async () => {
    const page = await open("/machines?add=asked", { "GET /strangers": { items: [STRANGERS[1]] } });
    expect([title(page), page.field("MAC address").value]).toEqual(["Add a machine", SECOND]);
  });

  it("is as good as any other when those that asked can’t be read", async () => {
    const page = await open("/machines?add", { "GET /strangers": refuse(500, "The database is busy.") });
    expect(title(page)).toBe("Add a machine");
    const all = await open("/machines?add=asked", { "GET /strangers": refuse(500, "The database is busy.") });
    expect([isOpen(all), all.app.get("main [role=alert]").text()]).toEqual([
      false,
      expect.stringContaining("The database is busy."),
    ]);
  });

  it("goes to the list when nobody asks any more", async () => {
    const page = await open("/machines?add=asked", { "GET /strangers": { items: [] } });
    expect([page.at(), isOpen(page)]).toEqual(["/machines?asked", false]);
    expect(page.app.get(".nb-empty h2").text()).toBe("Nobody is asking to boot");
  });
});

describe("adding all that asked to boot", () => {
  const names = (page: Opened): HTMLInputElement[] =>
    dialog(page)
      .findAll<HTMLInputElement>(".nb-pair input")
      .map((one) => one.element);
  async function name(page: Opened, ...all: string[]): Promise<void> {
    for (const [i, words] of all.entries()) await dialog(page).findAll(".nb-pair input")[i]!.setValue(words);
    await settled();
  }

  it("gives each a name, and all of them a group and their addresses", async () => {
    const page = await open("/machines?asked", {
      [SEVERAL]: { items: [added(41, "ceph06", "10.20.0.8"), added(42, "ceph07", "10.20.0.9")] },
      [`${FREE}?count=2&group_id=1`]: { items: ["10.20.0.8", "10.20.0.9"] },
    });
    await follow(page, "Add both…");
    expect(page.at()).toBe("/machines?asked&add=asked");
    expect(title(page)).toBe("Add 2 machines that asked");
    expect(names(page)[0]).toBe(document.activeElement);
    expect(names(page).map((one) => one.getAttribute("aria-label"))).toEqual([
      `Name for ${FIRST}`,
      `Name for ${SECOND}`,
    ]);
    expect(texts(dialog(page), ".nb-pair p")).toEqual([
      `${FIRST}Asked 2 min ago, from 10.20.0.151`,
      `${SECOND}Asked 6 min ago`,
    ]);
    expect(look(page)).toEqual(["No names yet", "They have nothing to boot yet."]);
    expect(beneath(page, "Group")).toBe("A group says what they boot.");
    expect(options(page, "Address")).toEqual(["From DHCP", "The next free ones"]);

    await name(page, "ceph06");
    expect([look(page)[0], isOff(page), button(page).text()]).toEqual(["ceph06", true, "Add both"]);
    await name(page, "ceph06", "ceph07");
    await choose(page, "Group", "Storage");
    await choose(page, "Address", "The next free ones");
    expect(look(page)).toEqual(["ceph06 and ceph07", "They install at their next boot."]);
    expect(page.app.findAll(".nb-look .nb-of-rocky")).toHaveLength(2);
    expect([beneath(page, "Group"), beneath(page, "Address")]).toEqual([
      "It boots Rocky Linux 9.",
      "10.20.0.8 and 10.20.0.9",
    ]);
    await add(page);
    expect(sent(page, SEVERAL)).toEqual({
      machines: [
        { name: "ceph06", group_id: 1, interfaces: [{ mac: FIRST, next_free_on: 1, fixed: true }] },
        { name: "ceph07", group_id: 1, interfaces: [{ mac: SECOND, next_free_on: 1, fixed: true }] },
      ],
    });
    expect(said()).toEqual([
      [
        "ceph06 and ceph07 are added.",
        "They have 10.20.0.8 and 10.20.0.9. Both are in Storage, waiting for their next boot.",
      ],
    ]);
    expect([isOpen(page), page.at()]).toEqual([false, "/machines?asked"]);
  });

  it("adds none when somebody thinks better of it", async () => {
    const page = await open("/machines?asked");
    await follow(page, "Add both…");
    await page.press("Cancel");
    expect([isOpen(page), page.at(), said()]).toEqual([false, "/machines?asked", []]);
  });

  it("can leave one out, and goes on from there", async () => {
    const page = await open("/machines?add=asked", { [SEVERAL]: { items: [added(41, "ceph07")] } });
    await name(page, "ceph06", "ceph07");
    await dialog(page).get(`[aria-label="Not ${FIRST}"]`).trigger("click");
    await settled();
    expect([title(page), button(page).text(), look(page)[0]]).toEqual([
      "Add a machine that asked",
      "Add machine",
      "ceph07",
    ]);
    expect(document.activeElement).toBe(names(page)[0]);
    expect(dialog(page).findAll(".nb-pair button"), "one is left").toHaveLength(0);
    expect(options(page, "Address")).toEqual(["From DHCP", "The next free one", "One I name"]);
    await add(page);
    expect(sent(page, SEVERAL)).toEqual({
      machines: [{ name: "ceph07", group_id: null, interfaces: [{ mac: SECOND }] }],
    });
    expect(said()).toEqual([["ceph07 is added.", "Nothing to boot yet."]]);
    expect(page.at()).toBe("/machines");
  });

  it("can be very many", async () => {
    const items = Array.from({ length: 12 }, (_, i) => ({ ...STRANGERS[0]!, mac: `9c:6b:00:1e:42:${10 + i}` }));
    const page = await open("/machines?asked", {
      "GET /strangers": { items },
      [`${FREE}?count=12`]: { items: ["10.20.0.8", "10.20.0.9"] },
    });
    await follow(page, "Add all 12…");
    expect([title(page), button(page).text()]).toEqual(["Add 12 machines that asked", "Add 12 machines"]);
    expect([page.app.findAll(".nb-look .nb-ico").length, page.app.get(".nb-look .nb-ico-more").text()]).toEqual([
      4,
      "+9",
    ]);
    await choose(page, "Address", "The next free ones");
    expect(wrong(page)).toEqual(["Servers has not enough addresses left that are free."]);
  });

  it("says at each what is wrong with it, and at the rest what is wrong with all", async () => {
    const page = await open("/machines?add=asked");
    await name(page, "ceph01", "ceph06");
    expect([wrong(page), isOff(page)]).toEqual([["ceph01 is already a machine, in Storage."], true]);
    await name(page, "ceph06", "CEPH06");
    expect([wrong(page), isOff(page)]).toEqual([["CEPH06 is in this list twice."], true]);
    await name(page, "ceph06", "ceph07");
    expect([wrong(page), isOff(page)]).toEqual([[], false]);

    const fields = {
      "machines.0.name": "Ceph 06 calls itself ceph06 already.",
      "machines.1.interfaces.0.mac": "ceph02 has this one.",
      "machines.0.group_id": "This group is not here.",
      "machines.1.group_id": "This group is not here.",
    };
    page.server.answers[SEVERAL] = refuse(422, "no", { fields });
    await add(page);
    expect(wrong(page)).toEqual([
      "Ceph 06 calls itself ceph06 already.",
      "ceph02 has this one.",
      "This group is not here.",
    ]);
    expect([above(page), document.activeElement]).toEqual([[], names(page)[0]]);
    await dialog(page).get(`[aria-label="Not ${SECOND}"]`).trigger("click");
    await settled();
    expect(wrong(page), "nobody knows yet what is wrong with the rest").toEqual([]);

    const none = "Servers has no address left that is free.";
    page.server.answers[SEVERAL] = refuse(422, none, { fields: { "machines.0.interfaces.0.address": none } });
    await add(page);
    expect(wrong(page)).toEqual([none]);
    page.server.answers[SEVERAL] = refuse(500, "The database is busy.");
    await add(page);
    expect(above(page)).toEqual(["The database is busy."]);
  });
});

describe("adding several at once", () => {
  const LIST = "One machine a line: its name, its MAC, and an address if it has its own";
  const HELP = "Paste it from a spreadsheet or a packing list: commas and tabs are fine too.";
  const write = async (page: Opened, ...lines: string[]): Promise<void> => page.fill(LIST, lines.join("\n"));
  const line = (n: number): string => `node${n}\t52:54:00:4a:19:0${n}\t10.20.0.10${n}`;
  const checked = (page: Opened): string[] => texts(dialog(page), ".alert, .nb-wrong-lines li");

  it("takes a list, and says line by line how it is", async () => {
    const page = await open("/machines?add&group=storage", {
      [SEVERAL]: { items: [1, 2, 3, 4].map((n) => added(40 + n, `node${n}`, `10.20.0.10${n}`)) },
    });
    await follow(page, "Add several at once");
    expect(page.at(), "the group goes with it").toBe("/machines?add=several&group=storage");
    expect(document.activeElement).toBe(page.field(LIST));
    expect(beneath(page, LIST)).toBe(HELP);
    expect(look(page)).toEqual(["No machines yet", ""]);
    expect([checked(page), isOff(page), button(page).text()]).toEqual([
      ["Each is looked at here while you write it."],
      true,
      "Add machines",
    ]);

    await write(page, line(1));
    expect(look(page)).toEqual(["node1", "In Storage, installing Rocky Linux 9."]);
    expect([checked(page), button(page).text()]).toEqual([["1 line, and it is fine"], "Add machine"]);
    await write(page, line(1), line(2), "", line(3), line(4));
    expect(look(page)).toEqual(["4 machines", "All in Storage, all installing Rocky Linux 9."]);
    expect(texts(page, ".nb-look .nb-app")).toEqual(["node1", "node2", "node3", "node4"]);
    expect([checked(page), beneath(page, "Group")]).toEqual([["4 lines, all of them fine"], "It boots Rocky Linux 9."]);

    await add(page);
    expect(sent(page, SEVERAL)).toEqual({
      machines: [1, 2, 3, 4].map((n) => ({
        name: `node${n}`,
        group_id: 1,
        interfaces: [{ mac: `52:54:00:4a:19:0${n}`, address: `10.20.0.10${n}`, fixed: true }],
      })),
    });
    expect(said()).toEqual([["4 machines are added.", "All are in Storage, waiting for their next boot."]]);
    expect([isOpen(page), page.at()]).toEqual([false, "/machines"]);
  });

  it("says how they begin where that is not to install in their group", async () => {
    const page = await open("/machines?add=several", {
      [ALL]: {
        ...FLEET,
        groups: [EMPTY, { ...STORAGE, paused: true }, group(8, "Lab", MEMTEST), group(9, "Help", RESCUE)],
      },
    });
    await write(page, line(1), line(2), line(3), line(4), line(5));
    expect(texts(page, ".nb-look .nb-app")).toEqual(["node1", "node2", "node3", "+2and more"]);
    const says: Record<string, string> = {};
    for (const name of options(page, "Group")) {
      await choose(page, "Group", name);
      says[name] = `${beneath(page, "Group")} ${look(page)[1]}`;
    }
    expect(says).toEqual({
      "No group": "A group says what they boot. They have nothing to boot yet.",
      Databases: "Each of its machines decides for itself. They have nothing to boot yet.",
      Storage: "It boots Rocky Linux 9. They are not asked to install, as network boot is off for Storage.",
      Lab: "It boots Memtest86+ 7. All in Lab, all starting Memtest86+ 7.",
      Help: "It boots Rescue shell. They can’t boot: Rescue shell has no kernel yet.",
    });
  });

  it("leads to the lines that something is wrong with", async () => {
    const page = await open("/machines?add=several");
    await write(page, "web01 52:54:00:4a:19:01");
    expect(checked(page)).toEqual(["It needs another look", "Line 1web01 is already a machine, in Web servers."]);
    await write(
      page,
      line(1),
      "node2 52:54:00:4a",
      "node3",
      "",
      "node1",
      "web02 52:54:00:4a:19:07",
      "52:54:00:4a:19:08",
    );
    expect(checked(page)).toEqual([
      "5 of 6 need another look",
      "Line 2A MAC has six parts, and this has four.",
      "Line 3It has no MAC.",
      "Line 5node1 is in this list twice.",
      "Line 6web02 is already a machine, in Web servers.",
      "and 1 more",
    ]);
    expect(isOff(page)).toBe(true);
    await page.press("Line 5");
    const area = page.field(LIST) as unknown as HTMLTextAreaElement;
    expect(document.activeElement).toBe(area);
    expect(area.value.slice(area.selectionStart, area.selectionEnd)).toBe("node1");
  });

  it("says at its line what the server knows and this page does not", async () => {
    const fields = {
      "machines.1.interfaces.0.mac": "ceph02 has this one.",
      "machines.2.interfaces.0.address": "ceph02 has this one. The next free one is 10.20.0.80.",
      "machines.0.group_id": "This group is not here.",
    };
    const page = await open("/machines?add=several", { [SEVERAL]: refuse(422, "no", { fields }) });
    await write(page, line(1), "", line(2), line(3));
    await add(page);
    expect(checked(page)).toEqual([
      "2 of 3 need another look",
      "Line 3ceph02 has this MAC.",
      "Line 4ceph02 has this address. The next free one is 10.20.0.80.",
    ]);
    expect(wrong(page)).toEqual(["This group is not here."]);
    expect(document.activeElement, "the first of them").toBe(page.field("Group"));
    expect(isOff(page), "it may have been put right elsewhere").toBe(false);
    await write(page, line(1), line(2), "node3 52:54:00:4a:19:03 10.20.0.80");
    expect(checked(page)).toEqual(["1 of 3 need another look", "Line 2ceph02 has this MAC."]);

    page.server.answers[SEVERAL] = refuse(422, "no", { fields: { machines: "1000 machines can be added at a time." } });
    await add(page);
    expect(above(page)).toEqual(["1000 machines can be added at a time."]);
    expect(texts(dialog(page), ".alert-success")).toEqual(["3 lines, all of them fine"]);
    await page.press("Cancel");
    expect([isOpen(page), page.at()]).toEqual([false, "/machines"]);
  });
});

describe("a copy of a machine", () => {
  const TWO = [
    card({ address: WEB01.address, network: ON_SERVERS, fixed: true, mtu: 9000, dns_name: "web01.example.net" }),
    card({ name: "eno2", mac: "52:54:00:4a:10:99", primary: false, address: "10.20.0.77", network: ON_SERVERS }),
  ];
  const web01 = (more: Partial<MachineInFull> = {}): MachineInFull =>
    inFull(WEB01, { comment: "Rack 1", hostname: "www", variables: { packages: "nginx" }, cmdline: "quiet", ...more });

  const MADE = inFull(WEB01, { id: 40, name: "web06", interfaces: [card()] });
  async function copy(one: MachineInFull, more: Record<string, Answer> = {}): Promise<Opened> {
    const page = await open(`/machines/${one.name}`, {
      [`${FREE}?count=1&after=${WEB01.address}`]: { items: ["10.20.0.10"] },
      ...answersFor([one, MADE]),
      [POST]: added(40, "web06", "10.20.0.10"),
      ...more,
    });
    await page.press("Make a copy…");
    return page;
  }

  it("has all but its names, its MAC and its address, and leads to it", async () => {
    const page = await copy(web01());
    expect(title(page)).toBe("Copy web01");
    expect(document.activeElement).toBe(page.field("Name"));
    expect(page.field("Name").placeholder).toBe("web06");
    expect(look(page)).toEqual(["No name yet", "Everything web01 has, but its name, its MAC and its address."]);
    expect([picked(page), beneath(page, "Address")]).toEqual([
      "As its groupDebian 13",
      "10.20.0.10, as web01 keeps its own",
    ]);
    expect([button(page).text(), isOff(page), texts(dialog(page), "a")]).toEqual(["Make the copy", true, []]);
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    await add(page);
    expect(sent(page)).toEqual({
      name: "web06",
      comment: "Rack 1",
      stage: "production",
      group_id: 3,
      boot_entry_id: null,
      template_id: null,
      cmdline: "quiet",
      variables: { packages: "nginx" },
      interfaces: [
        {
          name: "eno1",
          mac: MAC,
          fixed: false,
          next_free_on: 1,
          next_free_after: WEB01.address,
          gateway: "",
          mtu: 0,
          vlan: 0,
          primary: true,
        },
      ],
    });
    expect(said()).toEqual([
      ["web06 is added.", "It has 10.20.0.10. It is in Web servers, waiting for its next boot."],
    ]);
    expect(page.at()).toBe("/machines/web06");
  });

  it("has as many interfaces, and leads to where their MACs are written", async () => {
    const page = await copy(web01({ interfaces: TWO }));
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    await add(page);
    expect(sent(page)).toMatchObject({
      interfaces: [
        { name: "eno1", mac: MAC, fixed: true, mtu: 9000, next_free_after: WEB01.address, primary: true },
        { name: "eno2", fixed: false, next_free_on: 1, next_free_after: "10.20.0.77", primary: false },
      ],
    });
    expect(said()).toEqual([["web06 is added.", "eno2 still needs its MAC."]]);
    expect(page.at()).toBe("/machines/web06/edit");
  });

  it("can be in another group, and has its address beside theirs", async () => {
    const page = await copy(web01({ interfaces: [TWO[1]!, TWO[0]!] }), {
      [`${FREE}?count=1&group_id=1`]: { items: ["10.20.0.9"] },
    });
    await page.fill("Name", "ceph06");
    await page.fill("MAC address", MAC);
    await choose(page, "Group", "Storage");
    expect(beneath(page, "Address")).toBe("10.20.0.9, as web01 keeps its own");
    await add(page);
    const { group_id, interfaces } = sent(page) as MachineRequest;
    expect([group_id, interfaces![0]!.name]).toEqual([1, "eno2"]);
    expect(interfaces![1]).toMatchObject({ mac: MAC, next_free_on: 1 });
    expect(interfaces![1]!.next_free_after).toBeUndefined();
  });

  it("has its address after that of the machine where that is in no group", async () => {
    const bond = card({ name: "bond0", mac: "", primary: false }); // has none, and none is looked for
    const page = await copy(inFull({ ...WEB01, group_id: null }, { interfaces: [TWO[0]!, bond] }));
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    expect(beneath(page, "Address")).toBe("10.20.0.10, as web01 keeps its own");
    await add(page);
    const [, other] = (sent(page) as MachineRequest).interfaces!;
    expect(other).toEqual({ name: "bond0", fixed: false, gateway: "", mtu: 0, vlan: 0, primary: false });
  });

  it("has an address for good where that machine has any from DHCP, or where somebody names one", async () => {
    const page = await copy(web01({ interfaces: [card({ address: "", network: null })] }), {
      [`${FREE}?count=1&group_id=3`]: { items: ["10.20.0.10"] },
    });
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    await choose(page, "Address", "The next free one");
    await add(page);
    expect((sent(page) as MachineRequest).interfaces![0]).toMatchObject({ next_free_on: 1, fixed: true });

    const other = await copy(web01()); // whose address is only reserved
    await other.fill("Name", "web06");
    await other.fill("MAC address", MAC);
    await choose(other, "Address", "One I name");
    await other.fill("IP address", "10.20.0.50");
    await add(other);
    expect((sent(other) as MachineRequest).interfaces![0]).toMatchObject({ address: "10.20.0.50", fixed: true });
  });

  it("can take its address from DHCP all the same", async () => {
    const page = await copy(web01({ interfaces: TWO }));
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    await choose(page, "Address", "From DHCP");
    await add(page);
    const [first] = (sent(page) as MachineRequest).interfaces!;
    expect(first).toMatchObject({ mac: MAC, fixed: false, mtu: 9000 });
    expect(first!.next_free_on).toBeUndefined();
  });

  it("boots what the machine itself was told to", async () => {
    const page = await copy(inFull(BENCH01));
    expect(picked(page)).toBe("Memtest86+ 7");
    expect(selected(page, "Address")).toBe("From DHCP");
  });

  it("has the answer file that the machine itself was told to have, also while no other can be read", async () => {
    const page = await copy(web01({ own_template: WEBS }), { "GET /templates": refuse(500, "The database is busy.") });
    expect([selected(page, "Answer file"), wrong(page)]).toEqual(["web-preseed", ["The database is busy."]]);
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    await add(page);
    expect(sent(page)).toMatchObject({ template_id: WEBS.id });
  });

  it("does not choose that by itself, where the machine has nothing to boot", async () => {
    const page = await copy(inFull(KIOSK), { "GET /boot-entries": { items: [DEBIAN] } });
    expect(picked(page)).toBe("Nothing yet");
    expect(page.field("Name").placeholder).toBe("kiosk-lobby-2");
  });

  it("says over its fields what was refused of what is not shown", async () => {
    const page = await copy(web01({ interfaces: TWO }), {
      [POST]: refuse(422, "no", { fields: { "interfaces.1.address": "Servers has no address left that is free." } }),
    });
    await page.fill("Name", "web06");
    await page.fill("MAC address", MAC);
    await add(page);
    expect([above(page), wrong(page)]).toEqual([["Servers has no address left that is free."], []]);
  });

  it("can’t be made while the other machines can’t be read", async () => {
    const page = await copy(web01(), { [ALL]: refuse(500, "The database is busy.") });
    expect([isOpen(page), said()]).toEqual([false, [["That did not work.", "The database is busy."]]]);
    page.server.answers[ALL] = FLEET;
    await page.press("Make a copy…");
    expect(title(page)).toBe("Copy web01");
    await page.press("Cancel");
    expect([isOpen(page), page.at()]).toEqual([false, "/machines/web01"]);
  });
});

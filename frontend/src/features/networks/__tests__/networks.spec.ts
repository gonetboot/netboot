// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { machineOf } from "@/__tests__/fleet";
import { refuse, saves, signedIn, type Answer } from "@/__tests__/server";
import type { Address, AddressKind, Machine, Network } from "@/api/types";
import type { Holder, NetworkInFull } from "@/features/networks/api";
import { useToastsStore } from "@/stores/toasts";
import { pathOf } from "@/utils/slug";

// It is the middle of an afternoon, and stays it.
beforeEach(() => void vi.useFakeTimers({ now: new Date(2000, 11, 23, 14, 31), toFake: ["Date"] }));
afterEach(() => vi.useRealTimers());
const at = (date: number, hour: number, minute: number): string => new Date(2000, 11, date, hour, minute).toISOString();

type Settings = Omit<Network, "addresses">;
const settings = (id: number, name: string, subnet: string, more: Partial<Settings> = {}): Settings => ({
  id,
  name,
  comment: "",
  subnet,
  gateway: subnet.replace(/\d+\/\d+$/, "1"),
  name_servers: [],
  domain: "",
  mtu: 0,
  range_from: "",
  range_to: "",
  ...more,
});
const holder = (address: string, kind: AddressKind, more: Partial<Holder> = {}): Holder => ({
  address,
  kind,
  machine_id: more.machine?.id ?? null,
  machine: null,
  mac: "",
  hostname: "",
  lease_id: null,
  until: null,
  ...more,
});
const machineAt = (address: string, id: number, name: string, more: Partial<Holder> = {}): Holder =>
  holder(address, "machine", { machine: machineOf(name, "installed", { id }), mac: `52:54:00:4a:10:0${id}`, ...more });
const inFull = (network: Settings, ...addresses: Holder[]): NetworkInFull => ({ ...network, addresses });
const inShort = ({ addresses, ...network }: NetworkInFull): Network => ({
  ...network,
  addresses: addresses.map(({ address, kind, machine_id }): Address => ({ address, kind, machine_id })),
});

const SERVERS = inFull(
  settings(1, "Servers", "10.20.0.0/24", {
    comment: "Production, racks 1 to 4\n\nAsk Ben first.",
    name_servers: ["10.20.0.53", "10.20.0.54"],
    domain: "example.net",
    range_from: "10.20.0.150",
    range_to: "10.20.0.199",
  }),
  holder("10.20.0.0", "network"),
  holder("10.20.0.1", "gateway"),
  holder("10.20.0.5", "server"),
  ...[1, 2, 3, 4, 5, 6].map((id) => machineAt(`10.20.0.2${id}`, id, `web0${id}`)),
  holder("10.20.0.150", "lease", {
    machine: machineOf("web07", "installed", { id: 7 }),
    mac: "52:54:00:4a:10:07",
    until: at(24, 9, 0),
  }),
  holder("10.20.0.151", "lease", { mac: "9c:6b:00:1e:42:a7", until: at(23, 15, 30) }),
  holder("10.20.0.152", "lease", { mac: "9c:6b:00:1e:42:b1", hostname: "laptop", until: at(24, 9, 0) }),
  holder("10.20.0.158", "aside", { lease_id: 12, until: at(24, 11, 58) }),
  holder("10.20.0.255", "broadcast"),
);
const FREED = { ...SERVERS, addresses: SERVERS.addresses.filter(({ kind }) => kind !== "aside") };
const STORAGE = inFull(
  settings(2, "Storage", "10.20.8.0/24", { mtu: 9000, gateway: "" }),
  holder("10.20.8.0", "network"),
  machineAt("10.20.8.11", 11, "ceph01"),
  holder("10.20.8.255", "broadcast"),
);
const LAB = inFull(
  settings(3, "Lab", "10.40.0.0/24", { comment: "Not used yet" }),
  holder("10.40.0.0", "network"),
  holder("10.40.0.1", "gateway"),
  holder("10.40.0.255", "broadcast"),
);

const list = (...networks: NetworkInFull[]): object => ({ items: networks.map(inShort) });

const open = (address: string, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(address, {
    "GET /auth": signedIn({ role: "operator" }),
    "GET /networks": list(SERVERS, STORAGE, LAB),
    "GET /networks/1": SERVERS,
    "GET /networks/2": STORAGE,
    "GET /networks/3": LAB,
    ...more,
  });
const viewer = { "GET /auth": signedIn({ role: "viewer" }) };

const said = (): [string, string][] => useToastsStore().items.map(({ words, more }) => [words, more ?? ""]);
const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
const texts = (page: Opened, what: string): string[] => page.app.findAll(what).map((one) => plain(one.text()));
const rows = (page: Opened): string[] => texts(page, "main .nb-row");
const errors = (page: Opened): string[] => texts(page, ".invalid-feedback");
const looks = (page: Opened): string[] => texts(page, ".nb-look b, .nb-look p"); // the name and what is said of it
const bar = (page: Opened): string => (page.app.find(".nb-save").exists() ? page.app.get(".nb-save p").text() : "");
async function giveOut(page: Opened): Promise<void> {
  page.app.get<HTMLInputElement>("[role=switch]").element.click();
  await settled();
}

describe("the networks", () => {
  it("each say what they are, and draw who is on them", async () => {
    const page = await open("/networks");
    expect(texts(page, "main .card h2")).toEqual(["Servers", "Storage", "Lab"]);
    expect(texts(page, "main .nb-facts")).toEqual([
      "Addresses10.20.0.0/24Gateway10.20.0.1Gives out10.20.0.150 to .199",
      "Addresses10.20.8.0/24GatewayNoneGives outNone from hereMTU9000",
      "Addresses10.40.0.0/24Gateway10.40.0.1Gives outNone from here",
    ]);
    expect(texts(page, "main .nb-map-key")).toEqual([
      "6 machines3 given out by DHCP46 free to give out1 set aside4 reserved",
      "1 machine2 reserved",
      "Nobody is on it yet.",
    ]);
    await page.app.get("main .card a").trigger("click");
    await settled();
    expect(page.at()).toBe("/networks/servers");
    expect([page.app.get("h1").text(), document.title]).toEqual(["Servers", "Servers · Netboot"]);
    expect(page.app.get(".nb-side [aria-current=page], .nb-side .active").text()).toBe("Networks");
  });

  it("say all of an address where a range ends with other numbers than it begins", async () => {
    const campus = settings(4, "Campus", "10.60.0.0/16", { range_from: "10.60.1.0", range_to: "10.60.19.255" });
    const page = await open("/networks", { "GET /networks": list(inFull(campus)) });
    expect(texts(page, "main .nb-facts dd").at(-1)).toBe("10.60.1.0 to 10.60.19.255");
    expect(texts(page, "main .nb-map-key li"), "what it gives out is said though nobody has any yet").toContain(
      "4,864 free to give out",
    );
  });

  it("are none to begin with, which leads to the first one", async () => {
    const page = await open("/networks", { "GET /networks": list() });
    expect(page.app.get("main h2").text()).toBe("No networks yet");
    expect(plain(page.app.get(".nb-nothing p").text())).toBe(
      "Machines get their address from your own DHCP server until you add one. Add a network to give machines an address of their own, or to have Netboot give out addresses.",
    );
    await page.app.get(".nb-nothing button").trigger("click");
    expect(page.app.get("dialog h2").text()).toBe("Add a network");
  });

  it("are only looked at by whoever may not change them", async () => {
    const page = await open("/networks", { ...viewer, "GET /networks": list() });
    expect(page.app.get(".nb-nothing p").text()).toBe(
      "Machines get their address from your own DHCP server until you add one.",
    );
    expect(texts(page, "main button")).toEqual([]);
  });
});

describe("another network", () => {
  it("is drawn while it is written, and then added", async () => {
    const page = await open("/networks", {
      "POST /networks": (body: unknown) => ({
        ...settings(4, "Office", "10.30.0.0/24"),
        ...(body as object),
        name: "Office",
      }),
    });
    await page.press("Add network");
    expect(document.activeElement).toBe(page.field("Name"));
    expect(looks(page)).toEqual(["A new network", "Its addresses are drawn here as you write them."]);
    await page.fill("Name", "Office ");
    await page.fill("Addresses", "10.30.0.0/24");
    expect(looks(page)).toEqual(["Office", "254 addresses for machines. 10.30.0.0 and 10.30.0.255 are reserved."]);
    await page.fill("Gateway", "10.30.0.1");
    const said253 = "10.30.0.0, 10.30.0.1 and 10.30.0.255 are reserved.";
    await page.fill("Name servers", "10.30.0.53, 1.1.1.1, 10.30.0.1");
    expect(looks(page)[1], "nobody is given that of a name server").toBe(
      "252 addresses for machines. 10.30.0.0, 10.30.0.1, 10.30.0.53 and 10.30.0.255 are reserved.",
    );
    await page.fill("Name servers", "");
    expect(looks(page)).toEqual(["Office", `253 addresses for machines. ${said253}`]);
    await page.fill("Name servers", "10.20.0.53,10.20.0.54, ");
    const spots = (): string[] => page.app.findAll(".nb-look .nb-spot").map((spot) => spot.classes().at(-1)!);
    expect(spots().flatMap((look, i) => (look === "nb-spot" ? [] : [[i, look]]))).toEqual([
      [0, "nb-spot-own"],
      [1, "nb-spot-own"],
      [255, "nb-spot-own"],
    ]);
    await giveOut(page);
    expect([page.field("From").value, page.field("To").value]).toEqual(["10.30.0.100", "10.30.0.199"]);
    expect(looks(page)).toEqual(["Office", `253 addresses for machines, 100 of them to give out. ${said253}`]);
    expect(spots().filter((look) => look === "nb-spot-free")).toHaveLength(100);
    await page.fill("To", "10.30.0.109");
    expect(looks(page)).toEqual(["Office", `253 addresses for machines, 10 of them to give out. ${said253}`]);

    page.server.answers["GET /networks"] = list(SERVERS, STORAGE, LAB, inFull(settings(4, "Office", "10.30.0.0/24")));
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.server.asked).toHaveBeenCalledWith("POST /networks", {
      name: "Office ",
      subnet: "10.30.0.0/24",
      gateway: "10.30.0.1",
      name_servers: ["10.20.0.53", "10.20.0.54"],
      range_from: "10.30.0.100",
      range_to: "10.30.0.109",
    });
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(said()).toEqual([["Office is added.", "It has a map of its own on this page."]]);
    expect(texts(page, "main .card h2")).toEqual(["Servers", "Storage", "Lab", "Office"]);
  });

  it("is offered a range that goes along with its addresses, until somebody writes another", async () => {
    const page = await open("/networks");
    const range = (): string[] => [page.field("From").value, page.field("To").value];
    await page.press("Add network");
    await giveOut(page);
    expect(range(), "there is no network yet for it to be in").toEqual(["", ""]);
    await page.fill("Addresses", "10.30.0.0/24");
    expect(range()).toEqual(["10.30.0.100", "10.30.0.199"]);
    await page.fill("Addresses", "10.30.0.0/2");
    expect(range(), "that is no network, on the way to one").toEqual(["10.30.0.100", "10.30.0.199"]);
    await page.fill("Addresses", "10.30.0.0/22");
    expect(range()).toEqual(["10.30.1.144", "10.30.3.31"]);
    await page.fill("To", "10.30.3.40");
    await page.fill("Addresses", "10.30.0.0/23");
    expect(range()).toEqual(["10.30.1.144", "10.30.3.40"]);
    expect(looks(page), "it reaches out of the network").toEqual([
      "A new network",
      "510 addresses for machines. 10.30.0.0 and 10.30.1.255 are reserved.",
    ]);
    await giveOut(page);
    expect(page.app.text()).not.toContain("From");
    await giveOut(page);
    expect(range()).toEqual(["10.30.1.144", "10.30.3.40"]);
  });

  it("is told what is wrong beside each field, or over the form", async () => {
    const page = await open("/networks", {
      "POST /networks": refuse(422, "name: It needs a name.", {
        fields: { name: "It needs a name.", subnet: "It needs its addresses, such as 10.20.0.0/24." },
      }),
    });
    await page.press("Add network");
    await giveOut(page);
    const add = async (): Promise<string[]> => {
      await page.app.get("dialog form").trigger("submit");
      await settled();
      return errors(page);
    };
    expect(await add()).toEqual(["It needs a name.", "It needs its addresses, such as 10.20.0.0/24."]);
    expect(page.app.find("dialog [role=alert]").exists()).toBe(false);
    await page.fill("Addresses", "10.30.0.0/24");
    await page.fill("From", "");
    await page.fill("To", " ");
    expect(await add(), "the server would take it for none").toEqual([
      "Say where they begin and end, or switch this off.",
    ]);
    await giveOut(page);
    page.server.answers["POST /networks"] = refuse(500, "The database does not answer.");
    expect(await add()).toEqual([]);
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

describe("one network", () => {
  it("says who has which address, the first and the last of them, and all when asked", async () => {
    const page = await open("/networks/servers");
    expect(plain(page.app.get(".nb-hero p").text())).toBe(
      "10.20.0.0/24, 7 machines and 2 others. Production, racks 1 to 4. Ask Ben first.",
    );
    expect(texts(page, ".nb-tile-head")).toEqual([
      "Its addresses10.20.0.0 to 10.20.0.255",
      "Who has which14 in use",
      "About it",
      "What machines are told",
      "Giving out addresses",
    ]);
    const first = [
      "10.20.0.0 Network address",
      "10.20.0.1 Gateway",
      "10.20.0.5 This server",
      "10.20.0.21 web01, 52:54:00:4a:10:01",
      "10.20.0.22 web02, 52:54:00:4a:10:02",
      "10.20.0.23 web03, 52:54:00:4a:10:03",
    ];
    const last = [
      expect.stringMatching(
        /^10\.20\.0\.151 Not one of your machines, 9c:6b:00:1e:42:a7 Lease ends at (3:30 PM|15:30)$/,
      ),
      expect.stringMatching(
        /^10\.20\.0\.152 Not one of your machines, laptop, 9c:6b:00:1e:42:b1 Lease ends tomorrow, 0?9:00( AM)?$/,
      ),
      expect.stringMatching(
        /^10\.20\.0\.158 Set aside: something else answered to it Until tomorrow, 11:58( AM)? Free it: 10\.20\.0\.158$/,
      ),
      "10.20.0.255 Broadcast address",
    ];
    expect(rows(page)).toEqual([...first, ...last]);
    expect(texts(page, ".nb-row-under"), "on a phone only what is said there has a line of its own").toHaveLength(3);
    await page.press("Show all 14");
    expect(rows(page)).toHaveLength(14);
    expect(rows(page)[9], "it took one that is given out").toMatch(/^10\.20\.0\.150 web07, .* Lease ends tomorrow/);
    await page.press("Show fewer");
    expect(rows(page)).toHaveLength(10);
    await page.app.findAll("main .nb-row")[3]!.trigger("click");
    await settled();
    expect(page.at()).toBe("/machines/web01");
  });

  it("says it of all of them where they are few", async () => {
    const ten = { ...SERVERS, addresses: SERVERS.addresses.slice(0, 10) };
    const page = await open("/networks/servers", { "GET /networks/1": ten });
    expect(rows(page)).toHaveLength(10);
    expect(page.app.text()).not.toContain("Show all");
  });

  it("opens a machine by its square", async () => {
    const page = await open("/networks/servers");
    await page.app.findAll(".nb-map .nb-spot")[24]!.trigger("click");
    await settled();
    expect(page.at()).toBe("/machines/web04");
  });

  it.each([
    [LAB, "10.40.0.0/24, nobody on it yet. Not used yet."],
    [inFull(LAB, holder("10.40.0.9", "lease")), "10.40.0.0/24, none of your machines and 1 other. Not used yet."],
    [STORAGE, "10.20.8.0/24, 1 machine."],
  ])("says in a line who is on it (%#)", async (network, words) => {
    const page = await open(`/networks/${pathOf(network.name)}`, { "GET /networks/3": network });
    expect(plain(page.app.get(".nb-hero p").text())).toBe(words);
  });

  it("says how somebody gets an address on it while nobody has one", async () => {
    const page = await open("/networks/lab");
    expect(rows(page)).toEqual(["10.40.0.0 Network address", "10.40.0.1 Gateway", "10.40.0.255 Broadcast address"]);
    const words = (): string => plain(page.app.get("main .grid .card .form-text").text());
    expect(words()).toBe("The rest is free. Give one to a machine on its own page, or switch on giving them out.");
    expect(page.app.get<HTMLInputElement>("[role=switch]").element.checked).toBe(false);
    page.server.answers["GET /networks/3"] = { ...LAB, range_from: "10.40.0.100", range_to: "10.40.0.199" };
    await page.router.push("/networks");
    await page.router.push("/networks/lab");
    await settled();
    expect(words()).toBe("The rest is free. Give one to a machine on its own page.");
  });

  it("is only looked at by whoever may not change it", async () => {
    const page = await open("/networks/servers", viewer);
    expect(page.app.find("form").exists()).toBe(false);
    expect(texts(page, ".nb-facts")).toEqual([
      "Addresses10.20.0.0/24Gateway10.20.0.1Name servers10.20.0.53, 10.20.0.54Domainexample.netGives out10.20.0.150 to .199",
    ]);
    expect(texts(page, "main button").filter(Boolean)).toEqual(["Next free address", "Show all 14"]);
    await page.router.push("/networks/lab");
    await settled();
    expect(plain(page.app.get("main .grid .card .form-text").text())).toBe("The rest is free.");
  });

  it("is not there, or not any more", async () => {
    const page = await open("/networks/attic");
    expect([page.app.get("h1").text(), page.app.get("a.nb-back").attributes("href")]).toEqual([
      "There is nothing here",
      "/networks",
    ]);
    expect(page.app.text()).toContain("Nothing here is called attic. It may have another name by now.");
  });
});

describe("what a network is", () => {
  it("is changed, counted and saved together", async () => {
    const { addresses, ...before } = SERVERS;
    const words = { gateway: "10.20.0.254", domain: "lab.example.net", comment: "", range_from: "", range_to: "" };
    const after = { ...before, ...words, name: "Production", name_servers: [], mtu: 1400 };
    const page = await open("/networks/servers");
    expect(bar(page)).toBe("");
    await page.fill("Name", " Production");
    await page.fill("Comment", "");
    await page.fill("Gateway", "10.20.0.254");
    await page.fill("Name servers", "");
    await page.fill("Domain", "lab.example.net");
    await page.fill("MTU", " 1400");
    await giveOut(page);
    expect(bar(page)).toBe("You changed 7 things");
    saves(page.server, "/networks/1", { ...after, addresses });
    await page.press("Save");
    const sent = { ...words, name: " Production", name_servers: [], mtu: 1400 };
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /networks/1", sent);
    expect([bar(page), page.app.get("h1").text(), page.field("MTU").value]).toEqual(["", "Production", "1400"]);
    expect(said()).toEqual([["Saved.", ""]]);
    page.server.answers["PATCH /networks/1"] = { ...after, mtu: 0 };
    await page.fill("MTU", "");
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /networks/1", { mtu: 0 });
  });

  it("is asked about by its name when somebody leaves before it is saved", async () => {
    const page = await open("/networks/servers");
    await page.fill("Domain", "");
    await page.app.get("a.nb-back").trigger("click");
    await settled();
    expect(page.app.get("dialog p").text()).toBe("You changed Servers, and that is not saved.");
    await page.press("Leave");
    expect(page.at()).toBe("/networks");
  });

  it("is put back as it is saved, with the range that it had", async () => {
    const page = await open("/networks/servers");
    await page.fill("Addresses", "10.21.0.0/24");
    await giveOut(page);
    expect(bar(page)).toBe("You changed 2 things");
    await giveOut(page);
    expect([page.field("From").value, bar(page)], "it was not one that was offered").toEqual([
      "10.20.0.150",
      "You changed 1 thing",
    ]);
    await page.press("Undo");
    expect([page.field("Addresses").value, bar(page)]).toEqual(["10.20.0.0/24", ""]);
  });

  it("says all that is wrong at the fields", async () => {
    const fields = {
      name: "It needs a name.",
      subnet: "This would leave web01 off the network. The addresses of its machines have to stay on it.",
      mtu: "An MTU is from 68 to 65535. Without one, machines are told none.",
      range_to: "Say where they end as well.",
    };
    const page = await open("/networks/servers", {
      "PATCH /networks/1": refuse(422, "name: It needs a name.", { fields }),
    });
    await page.fill("Name", "");
    await page.fill("Addresses", "10.20.0.128/25");
    await page.fill("MTU", "large");
    await page.fill("To", "");
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /networks/1", {
      name: "",
      subnet: "10.20.0.128/25",
      mtu: -1,
      range_from: "10.20.0.150",
      range_to: "",
    });
    expect(errors(page)).toEqual(Object.values(fields));
    expect(document.activeElement).toBe(page.field("Name"));
    expect([bar(page), page.field("MTU").value]).toEqual(["You changed 4 things", "large"]);
    await page.press("Undo");
    await page.fill("From", "");
    await page.fill("To", "");
    await page.press("Save");
    expect(errors(page)).toEqual(["Say where they begin and end, or switch this off."]);
  });
});

describe("the next free address", () => {
  function clipboard(writeText?: (words: string) => Promise<void>): void {
    Object.defineProperty(navigator, "clipboard", { value: writeText && { writeText }, configurable: true });
  }
  afterEach(() => clipboard());

  it("is copied, and said", async () => {
    const write = vi.fn<(words: string) => Promise<void>>().mockResolvedValue();
    clipboard(write);
    const page = await open("/networks/servers", { "GET /networks/1/free": { items: ["10.20.0.27"] } });
    await page.press("Next free address");
    expect(write).toHaveBeenCalledWith("10.20.0.27");
    expect(said()).toEqual([["10.20.0.27 is free, and copied.", ""]]);
  });

  it("is said where the browser would not copy it", async () => {
    const page = await open("/networks/servers", { "GET /networks/1/free": { items: ["10.20.0.27"] } });
    await page.press("Next free address");
    expect(said()).toEqual([
      ["This browser would not copy it.", "Select it, and copy it by hand."],
      ["10.20.0.27 is free.", ""],
    ]);
  });

  it("may be none, or not to be had", async () => {
    const page = await open("/networks/servers", { "GET /networks/1/free": { items: [] } });
    await page.press("Next free address");
    page.server.answers["GET /networks/1/free"] = refuse(500, "The database does not answer.");
    await page.press("Next free address");
    expect(said()).toEqual([
      ["No address is free here.", "Every one of Servers is in use."],
      ["That did not work.", "The database does not answer."],
    ]);
  });
});

describe("an address that was set aside", () => {
  it("is freed", async () => {
    const page = await open("/networks/servers", { "DELETE /networks/1/leases/12": undefined });
    page.server.answers["GET /networks/1"] = FREED;
    await page.press("Free it: 10.20.0.158");
    expect(page.server.asked).toHaveBeenCalledWith("DELETE /networks/1/leases/12");
    expect(said()).toEqual([["10.20.0.158 can be given out again.", ""]]);
    expect(texts(page, "main .nb-row .btn")).toEqual([]);
    expect(document.activeElement, "the button is gone that had the keyboard").toBe(page.app.get("main").element);
  });

  it("may have been freed by somebody else meanwhile, which the page then shows", async () => {
    const page = await open("/networks/servers", {
      "DELETE /networks/1/leases/12": refuse(404, "This address is not set aside any more."),
    });
    page.server.answers["GET /networks/1"] = FREED;
    await page.press("Free it: 10.20.0.158");
    expect(said()).toEqual([["It is not freed.", "This address is not set aside any more."]]);
    expect(texts(page, "main .nb-row .btn")).toEqual([]);
  });

  it("is freed once, however often that is pressed", async () => {
    let answer = (): void => undefined;
    const page = await open("/networks/servers", {
      "DELETE /networks/1/leases/12": () => new Promise<void>((resolve) => (answer = resolve)),
    });
    await page.press("Free it: 10.20.0.158");
    await page.press("Free it: 10.20.0.158");
    answer();
    await settled();
    expect(page.server.asked.mock.calls.filter(([request]) => request.startsWith("DELETE"))).toHaveLength(1);
    expect(said()).toHaveLength(1);
  });
});

describe("a network that is deleted", () => {
  const will = (page: Opened): string[] => texts(page, "dialog li");

  it("leaves the others, and asks no more about what was changed", async () => {
    const page = await open("/networks/lab", { "DELETE /networks/3": undefined });
    await page.fill("Name", "Laboratory");
    await page.press("Delete…");
    expect(texts(page, "dialog h2, dialog p")).toEqual([
      "Delete Lab?",
      "Nobody is on it, so nothing that runs notices.",
    ]);
    expect(will(page)).toEqual([
      "Its settings goIts gateway, name servers and domain. This can’t be undone.",
      "No machine changesNone has an address in 10.40.0.0/24.",
    ]);
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
    page.server.answers["GET /networks"] = list(SERVERS, STORAGE);
    await page.press("Delete…");
    await page.press("Delete");
    expect([page.at(), said()]).toEqual(["/networks", [["Lab is deleted.", ""]]]);
    expect(texts(page, "main .card h2")).toEqual(["Servers", "Storage"]);
  });

  it("takes along what was given out on it", async () => {
    const lab = inFull(LAB, holder("10.40.0.100", "lease"), holder("10.40.0.101", "lease"));
    const page = await open("/networks/lab", {
      "GET /networks/3": lab,
      "DELETE /networks/3": refuse(500, "The database does not answer."),
    });
    await page.press("Delete…");
    expect(texts(page, "dialog p")).toEqual([
      "None of your machines is set to be on it, but DHCP has given out addresses there.",
    ]);
    expect(will(page).slice(1)).toEqual([
      "2 addresses given out are forgottenWhoever has one keeps it until its lease ends, and gets none from here again.",
      "No machine changesNone is set to have an address in 10.40.0.0/24.",
    ]);
    await page.press("Delete");
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    page.server.answers["GET /networks/3"] = inFull(LAB, holder("10.40.0.100", "lease"));
    await page.router.push("/networks/servers");
    await page.router.push("/networks/lab");
    await settled();
    await page.press("Delete…");
    expect(will(page)[1]).toMatch(/^1 address given out is forgotten/);
  });

  it("has to wait while machines are on it", async () => {
    const page = await open("/networks/servers");
    await page.press("Delete…");
    expect(texts(page, "dialog h2, dialog p")).toEqual([
      "Servers can’t be deleted yet",
      "6 machines have an address on it. Move them to another network first, or have them take their address from DHCP.",
    ]);
    expect(texts(page, "dialog .nb-app")).toEqual(["web01", "web02", "web03", "web04", "web05", "web06"]);
    await page.press("Close");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it.each([
    [1, 1, ""],
    [8, 8, ""],
    [17, 7, "+10and more"],
    [1200, 7, "+1,193and more"],
  ])("shows of %i machines on it %i", async (all, shown, more) => {
    const machines = Array.from({ length: all }, (_, i) => machineOf(`web${i}`, "installed", { id: i + 1 }));
    const on = (machine: Machine, i: number): Holder => holder(`10.20.${i >> 8}.${i & 255}`, "machine", { machine });
    const twice = holder("10.20.9.9", "machine", { machine: machines[0]! }); // by another of its interfaces
    const page = await open("/networks/servers", {
      "GET /networks/1": inFull({ ...SERVERS, subnet: "10.20.0.0/16" }, ...machines.map(on), twice),
    });
    expect(page.app.get(".nb-hero p").text()).toContain(`, ${all.toLocaleString("en-US")} machine`);
    await page.press("Delete…");
    const apps = texts(page, "dialog .nb-app");
    expect(apps.slice(0, shown)).toEqual(machines.slice(0, shown).map((machine) => machine.name));
    expect(apps.slice(shown)).toEqual(more ? [more] : []);
    const words = page.app.get("dialog p").text();
    expect(words).toBe(
      all === 1
        ? "1 machine has an address on it. Move it to another network first, or have it take its address from DHCP."
        : `${all.toLocaleString("en-US")} machines have an address on it. Move them to another network first, or have them take their address from DHCP.`,
    );
  });
});

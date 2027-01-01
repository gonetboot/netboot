// SPDX-License-Identifier: Apache-2.0

import type { DOMWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, saves, signedIn, type Answer } from "@/__tests__/server";
import type { BootEntry } from "@/api/types";
import {
  BENCH01,
  card,
  DEBIAN,
  ENTRIES,
  entry,
  FILES,
  FLEET,
  group,
  inFull,
  KIOSK,
  MACHINES,
  machine,
  MEMTEST,
  ON_SERVERS,
  plain,
  said,
  SERVERS,
  STORAGE,
  texts,
  UNREAD,
  UPLINK,
  WEB,
  WEB01,
  WEB02,
  WEBS,
} from "@/features/machines/__tests__/fleet";
import type { CardRequest, MachineInFull, MachineRequest } from "@/features/machines/api";
import { pageOf } from "@/utils/pages";

afterEach(() => void vi.useRealTimers());

const web01 = (more: Partial<MachineInFull> = {}): MachineInFull => inFull(WEB01, more);
const bench01 = (more: Partial<MachineInFull> = {}): MachineInFull => inFull(BENCH01, more); // in no group, on DHCP
const FREE = "GET /networks/1/free";

async function open(one: MachineInFull, more: Record<string, Answer> = {}): Promise<Opened> {
  return openApp(`/machines/${pageOf("machine-edit", one).params.name}/edit`, {
    "GET /auth": signedIn({ role: "operator" }),
    "GET /machines": FLEET,
    "GET /boot-entries": { items: ENTRIES },
    "GET /templates": { items: FILES },
    "GET /networks": { items: [SERVERS, UPLINK] },
    [`GET /machines/${one.id}`]: one,
    [`PATCH /machines/${one.id}`]: one,
    [`${FREE}?count=1`]: { items: ["10.20.0.27"] },
    [`${FREE}?group_id=3&count=1`]: { items: ["10.20.0.28"] },
    ...more,
  });
}

// ---- what the page has in it. Each interface has a tile of its own, with the same fields.

const tiles = (page: Opened): string[] => texts(page, "main h2");
const tile = (page: Opened, title: string): DOMWrapper<Element> => {
  const found = page.app.findAll("main .card").find((one) => one.find("h2").text() === title);
  if (!found) throw new Error(`there is no tile ${title}, but ${tiles(page).join(", ")}`);
  return found;
};
const labels = (page: Opened, title: string): string[] => texts(tile(page, title), "label.form-label, legend");
const field = (page: Opened, title: string, label: string): HTMLInputElement => {
  const found = tile(page, title)
    .findAll("label")
    .find((one) => one.text() === label);
  if (!found) throw new Error(`there is no field ${label} in ${title}`);
  return document.getElementById(found.attributes("for")!) as HTMLInputElement;
};
const beneath = (input: HTMLInputElement): string => {
  const line = input.getAttribute("aria-describedby");
  return line ? document.getElementById(line)!.textContent.trim() : "";
};
const wrong = (page: Opened): string[] => texts(page, "main .invalid-feedback");
const note = (page: Opened): string => plain(texts(page, "main .alert").join());

// write leaves whoever writes in the field, and leave has them go on from it.
async function write(page: Opened, title: string, label: string, words: string): Promise<void> {
  const input = field(page, title, label);
  input.focus();
  input.value = words;
  input.dispatchEvent(new Event("input"));
  await settled();
}
async function leave(): Promise<void> {
  (document.activeElement as HTMLElement).blur();
  await settled();
}
const chosen = (page: Opened, title: string, label: string): string =>
  (field(page, title, label) as unknown as HTMLSelectElement).selectedOptions[0]!.text;
async function choose(page: Opened, title: string, label: string, option: string): Promise<void> {
  const select = field(page, title, label) as unknown as HTMLSelectElement;
  select.value = [...select.options].find(({ text }) => text === option)!.value;
  select.dispatchEvent(new Event("change"));
  await settled();
}
const press = async (page: Opened, title: string, button: string): Promise<void> => {
  const found = tile(page, title)
    .findAll("button")
    .find((one) => one.text() === button);
  (found!.element as HTMLButtonElement).click();
  await settled();
};
// What it boots, by the names of what can be picked, and which is.
const picks = (page: Opened): string[] => texts(tile(page, "What it boots"), ".nb-pick");
const picked = (page: Opened): string => texts(tile(page, "What it boots"), ".nb-pick:has(:checked)").join();
async function pick(page: Opened, name: string): Promise<void> {
  const found = tile(page, "What it boots")
    .findAll(".nb-pick")
    .find((one) => one.text().startsWith(name));
  await found!.get("input").setValue();
  await settled();
}

// What the server was told last.
const told = (page: Opened): MachineRequest => page.server.asked.mock.lastCall![1] as MachineRequest;
async function save(page: Opened): Promise<MachineRequest> {
  const before = page.server.asked.mock.calls.length;
  await page.press("Save");
  const sent = page.server.asked.mock.calls.slice(before).find(([request]) => request.startsWith("PATCH "));
  if (!sent) throw new Error(`nothing was sent, but ${wrong(page).join()}`);
  return sent[1] as MachineRequest;
}
const cardsSent = async (page: Opened): Promise<CardRequest[]> => (await save(page)).interfaces!;

const NETWORK = "Its network";
const ABOUT = "About it";
const OWN = "Its own settings";

describe("changing a machine", () => {
  it("shows what is set on it, and where the rest comes from", async () => {
    const page = await open(web01({ comment: "Rack 1, unit 12" }));
    expect(document.title).toBe("Edit web01 · Netboot");
    expect(texts(page, "main .nb-back")).toEqual(["web01"]);
    expect(texts(page, "main .nb-hero-words > *")).toEqual([
      "Edit web01",
      "What is set here is for this machine alone. What is empty comes from its group, its network or this server.",
    ]);
    expect(tiles(page)).toEqual(["What it boots", NETWORK, ABOUT, OWN]);

    expect(picks(page)).toEqual([
      "As its groupDebian 13",
      "Debian 13",
      "Memtest86+ 7",
      "Rescue shellIncomplete",
      "Rocky Linux 9",
    ]);
    expect(picked(page)).toBe("As its groupDebian 13");
    expect(labels(page, NETWORK)).toEqual(["Name", "MAC address", "Address", "Network", "IP address", "Gateway"]);
    expect([chosen(page, NETWORK, "Address"), chosen(page, NETWORK, "Network")]).toEqual([
      "Reserved on DHCP",
      "Servers",
    ]);
    expect(field(page, NETWORK, "IP address").value).toBe(WEB01.address);
    expect(field(page, NETWORK, "Gateway").placeholder).toBe("10.20.0.1");
    expect(beneath(field(page, NETWORK, "Gateway"))).toBe("Empty: the network’s own.");

    expect(field(page, ABOUT, "Name").value).toBe("web01");
    expect(field(page, ABOUT, "Hostname").placeholder).toBe("web01.example.net");
    expect([chosen(page, ABOUT, "Group"), chosen(page, ABOUT, "Stage")]).toEqual(["Web servers", "Production"]);
    expect(field(page, ABOUT, "Comment").value).toBe("Rack 1, unit 12");
    expect(chosen(page, OWN, "Disk to install onto")).toBe("As its group says");
    expect(texts(tile(page, OWN), ".form-text").slice(1)).toEqual([
      "Added after its boot entry’s and its group’s.",
      "These have the last word over its boot entry’s and its group’s.",
    ]);
  });

  it("sends what was changed and nothing else, and stays", async () => {
    const page = await open(web01());
    await pick(page, "Rocky Linux 9");
    await choose(page, ABOUT, "Stage", "Testing");
    await write(page, ABOUT, "Comment", "Rack 2, unit 21");
    expect(page.app.get(".nb-save p").text()).toBe("You changed 3 things");
    saves(page.server, `/machines/${WEB01.id}`, web01({ comment: "Rack 2, unit 21", stage: "testing" }));
    expect(await save(page)).toEqual({ boot_entry_id: 2, stage: "testing", comment: "Rack 2, unit 21" });
    expect(said()).toEqual([["Saved."]]);
    expect(page.at()).toBe("/machines/web01/edit");
    expect(page.app.find(".nb-save").exists()).toBe(false);
    expect(chosen(page, ABOUT, "Stage")).toBe("Testing");
  });

  it("is said of one that is in no group without speaking of any", async () => {
    const page = await open(bench01());
    expect(texts(page, "main .nb-hero-words p")).toEqual([
      "What is set here is for this machine alone. What is empty comes from its boot entry, its network or this server.",
    ]);
    expect(picks(page)[0]).toBe("Nothing yet");
    expect(picked(page)).toBe("Memtest86+ 7");
    expect(chosen(page, OWN, "Disk to install onto")).toBe("As its boot entry says");
    expect(texts(tile(page, OWN), ".form-text").slice(1)).toEqual([
      "Added after its boot entry’s.",
      "These have the last word over its boot entry’s.",
    ]);
    // No network is known here that it could have a domain from.
    expect(field(page, ABOUT, "Hostname").placeholder).toBe("bench01");
  });

  it("moves into another group, which has it boot something else", async () => {
    const page = await open(web01());
    await choose(page, ABOUT, "Group", "Storage");
    expect(picked(page)).toBe("As its groupRocky Linux 9");
    expect(tile(page, "What it boots").findAll(".nb-folder .nb-ico").length).toBe(2); // ceph01 and ceph02
    expect(await save(page)).toEqual({ group_id: STORAGE.id });
    await choose(page, ABOUT, "Group", "No group");
    expect(picked(page)).toBe("Nothing yet");
    expect(await save(page)).toEqual({ group_id: null });
  });

  it("can go back to what its group boots", async () => {
    const page = await open(inFull(machine("web09", WEB, MEMTEST)));
    expect(picked(page)).toBe("Memtest86+ 7");
    await pick(page, "As its group");
    expect(await save(page)).toEqual({ boot_entry_id: null });
  });

  describe("which file answers its installer", () => {
    const BOOTS = "What it boots";
    const webs = { "GET /machines": { ...FLEET, groups: [{ ...WEB, template: WEBS }] } };
    const leads = (page: Opened): string[] =>
      tile(page, BOOTS)
        .findAll("a")
        .map((link) => `${link.text()} at ${link.attributes("href")}`);

    it("is that of its group or of what it boots, until it has its own", async () => {
      const page = await open(web01());
      expect(chosen(page, BOOTS, "Answer file")).toBe("As its boot entry says: debian-answers");
      expect(leads(page)).toEqual(["Open debian-answers at /templates/debian-answers"]);
      page.app.unmount();

      const other = await open(web01(), webs);
      expect(chosen(other, BOOTS, "Answer file")).toBe("As its group says: web-preseed");
      expect(leads(other)).toEqual(["Open web-preseed at /templates/web-preseed"]);
      await choose(other, BOOTS, "Answer file", "debian-answers");
      expect(leads(other)).toEqual(["Open debian-answers at /templates/debian-answers"]);
      saves(other.server, `/machines/${WEB01.id}`, web01({ own_template: DEBIAN.template }));
      expect(await save(other)).toEqual({ template_id: 1 });
      expect(chosen(other, BOOTS, "Answer file")).toBe("debian-answers");

      await choose(other, BOOTS, "Answer file", "As its group says: web-preseed");
      expect(await save(other), "and again when that goes").toEqual({ template_id: null });
    });

    it("says so where its installer can’t read it, or where nothing asks for one", async () => {
      const page = await open(web01({ own_template: WEBS }));
      expect([chosen(page, BOOTS, "Answer file"), wrong(page)]).toEqual(["web-preseed", []]);
      await pick(page, "Rocky Linux 9");
      expect(wrong(page)).toEqual([`${UNREAD} Nothing is installed until that is another one.`]);
      await pick(page, "Memtest86+ 7");
      expect([wrong(page), texts(tile(page, BOOTS), ".form-text")]).toEqual([
        [],
        ["Memtest86+ 7 takes no answer file, so it only starts. Open web-preseed"],
      ]);
      await choose(page, BOOTS, "Answer file", "None");
      expect(labels(page, BOOTS), "there is nothing to say any more").not.toContain("Answer file");
      expect(await save(page)).toEqual({ boot_entry_id: MEMTEST.id, template_id: null });
    });

    it("stays the one that it has while the others can’t be read", async () => {
      const page = await open(web01({ own_template: WEBS }), {
        "GET /templates": refuse(500, "The database is busy."),
      });
      expect([chosen(page, BOOTS, "Answer file"), wrong(page)]).toEqual(["web-preseed", ["The database is busy."]]);
      expect(leads(page)).toEqual(["Open web-preseed at /templates/web-preseed"]);
    });
  });

  it("has its own disk, kernel options and variables", async () => {
    const page = await open(web01({ variables: { filesystem: "ext4" } }));
    await choose(page, OWN, "Disk to install onto", "Its only NVMe disk");
    await write(page, OWN, "Extra kernel options", "quiet");
    await tile(page, OWN).get("textarea").setValue("xfs");
    expect(await save(page)).toEqual({ cmdline: "quiet", variables: { filesystem: "xfs", disk_type: "nvme" } });
  });

  it("says of a new one what it does at its next boot", async () => {
    const one = await open(inFull(machine("web10", WEB, DEBIAN, "ready")));
    expect(texts(one, "main .nb-hero-words p")).toEqual(["A new machine that installs Debian 13 at its next boot."]);
    one.app.unmount();
    const other = await open(inFull(machine("bench02", null, MEMTEST, "ready")));
    expect(texts(other, "main .nb-hero-words p")).toEqual(["A new machine that starts Memtest86+ 7 at its next boot."]);
  });

  it("is not for a viewer", async () => {
    const page = await open(web01(), { "GET /auth": signedIn({ role: "viewer" }) });
    expect(texts(page, "main h1")).toEqual(["This page is for operators and admins"]);
    expect(page.server.asked).not.toHaveBeenCalledWith(`GET /machines/${WEB01.id}`);
  });

  it("follows what others change, and says when it is gone", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const page = await open(web01());
    await write(page, ABOUT, "Comment", "Rack 2");
    page.server.answers[`GET /machines/${WEB01.id}`] = web01({ stage: "retired", comment: "Rack 3" });
    vi.advanceTimersByTime(10_000);
    await settled();
    expect([chosen(page, ABOUT, "Stage"), field(page, ABOUT, "Comment").value]).toEqual(["Retired", "Rack 2"]);
    page.server.answers[`GET /machines/${WEB01.id}`] = refuse(404, "This machine is not here.");
    vi.advanceTimersByTime(10_000);
    await settled();
    expect(texts(page, ".nb-empty h1, .nb-empty p")).toEqual(["There is nothing here", "This machine is not here."]);
  });

  it("keeps what it boots while the others can’t be read", async () => {
    const page = await open(bench01(), { "GET /boot-entries": refuse(500, "The database is busy.") });
    expect(picks(page)).toEqual(["Nothing yet", "Memtest86+ 7"]);
    expect(wrong(page)).toEqual(["The database is busy."]);
  });

  describe("what it calls itself", () => {
    it("comes of its name and its network, unless it is told", async () => {
      const page = await open(web01());
      await write(page, ABOUT, "Name", "Web Server_7");
      expect(field(page, ABOUT, "Hostname").placeholder).toBe("web-server-7.example.net");
      await write(page, ABOUT, "Name", "web07.example.org");
      expect(field(page, ABOUT, "Hostname").placeholder).toBe("web07.example.org");
      await press(page, NETWORK, "DNS name, VLAN, MTU and IPv6");
      await write(page, ABOUT, "Hostname", "front");
      expect(field(page, NETWORK, "DNS name").placeholder).toBe("front.example.net");
    });

    it("has the domain that a variable says", async () => {
      const told = [{ name: "domain", value: "lab.example.net", hidden: false, from: "group" as const }];
      const page = await open(web01({ told }));
      expect(field(page, ABOUT, "Hostname").placeholder).toBe("web01.lab.example.net");
    });
  });

  describe("what another one has already", () => {
    it("is said of a name while it is being written, and of its own never", async () => {
      const page = await open(web01());
      await write(page, ABOUT, "Name", " WEB02 ");
      expect(beneath(field(page, ABOUT, "Name"))).toBe("web02 is already a machine, in Web servers.");
      await write(page, ABOUT, "Name", "bench01");
      expect(beneath(field(page, ABOUT, "Name"))).toBe("bench01 is already a machine.");
      await write(page, ABOUT, "Name", "Web01");
      expect(wrong(page)).toEqual([]);
    });

    it("is said of a MAC, however that is written", async () => {
      const page = await open(web01());
      const mac = field(page, NETWORK, "MAC address");
      await write(page, NETWORK, "MAC address", WEB02.mac.toUpperCase().replaceAll(":", "-"));
      expect(beneath(mac)).toBe("web02 has this one.");
      await write(page, NETWORK, "MAC address", WEB01.mac.replaceAll(":", ""));
      expect(wrong(page)).toEqual([]);
      await write(page, NETWORK, "MAC address", WEB01.mac.slice(0, 14));
      expect(beneath(mac)).toBe("A MAC has six parts, and this has five.");
    });

    it("is said of an address, with the next one that is free", async () => {
      const addresses = [
        { ...SERVERS.addresses[0]!, address: "10.20.0.1", kind: "gateway", machine_id: null },
        { ...SERVERS.addresses[0]!, address: "10.20.0.5", kind: "server", machine_id: null },
        { ...SERVERS.addresses[0]!, address: "10.20.0.151", kind: "lease", machine_id: null },
        ...SERVERS.addresses.filter(({ address }) => address !== "10.20.0.5"),
      ];
      const page = await open(web01({ interfaces: [card({ address: "10.20.0.90", network: ON_SERVERS })] }), {
        "GET /networks": { items: [{ ...SERVERS, addresses }, UPLINK] },
        [`${FREE}?after=${WEB02.address}`]: { items: ["10.20.0.27"] },
        [`${FREE}?after=10.20.0.1`]: { items: ["10.20.0.10"] },
        [`${FREE}?after=10.20.0.5`]: { items: [] },
      });
      const says = async (address: string): Promise<string> => {
        await write(page, NETWORK, "IP address", address);
        return beneath(field(page, NETWORK, "IP address"));
      };
      expect(await says(WEB02.address)).toBe("web02 has this one. The next free one is 10.20.0.27.");
      expect(await says("10.20.0.1")).toBe("This is the gateway of Servers. The next free one is 10.20.0.10.");
      expect(await says("10.20.0.5")).toBe("Netboot itself has this one.");
      expect(await says("10.20.0.151"), "it was given out for a while").toBe("");
      expect(await says("10.20.0.91")).toBe("");
    });
  });

  describe("its address", () => {
    it("is none of its own on DHCP, and is asked for once it is to have one", async () => {
      const page = await open(bench01());
      expect(labels(page, NETWORK)).toEqual(["Name", "MAC address", "Address"]);
      await choose(page, NETWORK, "Address", "Fixed");
      expect(beneath(field(page, NETWORK, "Address"))).toBe("Netboot writes it into the installed system.");
      expect(labels(page, NETWORK).slice(3)).toEqual(["Network", "IP address", "Gateway"]);
      // There are two networks, and nothing says which.
      expect(chosen(page, NETWORK, "Network")).toBe("None");
      await page.press("Save");
      expect(wrong(page)).toEqual(["Say which one, or which network it gets the next free one of."]);
      expect(page.server.asked).not.toHaveBeenCalledWith(`PATCH /machines/${BENCH01.id}`, expect.anything());

      await choose(page, NETWORK, "Network", "Servers");
      expect(wrong(page)).toEqual([]);
      expect(field(page, NETWORK, "IP address").placeholder).toBe("10.20.0.27");
      expect(beneath(field(page, NETWORK, "IP address"))).toBe("Empty: the next free one.");
      expect(await cardsSent(page)).toEqual([
        expect.objectContaining({ mac: BENCH01.mac, address: "", fixed: true, next_free_on: 1, primary: true }),
      ]);
    });

    it("is the next free one beside those of its group", async () => {
      const page = await open(web01({ interfaces: [card({ mac: WEB01.mac })] }));
      await choose(page, NETWORK, "Address", "Reserved on DHCP");
      expect(beneath(field(page, NETWORK, "Address"))).toBe("Only where Netboot itself gives out the addresses.");
      expect(chosen(page, NETWORK, "Network")).toBe("Servers"); // which is where the others are
      expect(field(page, NETWORK, "IP address").placeholder).toBe("10.20.0.28");
      const [sent] = await cardsSent(page);
      expect([sent!.next_free_on, sent!.fixed]).toEqual([1, false]);
    });

    it("is on the only network there is", async () => {
      const page = await open(bench01(), { "GET /networks": { items: [SERVERS] } });
      await choose(page, NETWORK, "Address", "Reserved on DHCP");
      expect(chosen(page, NETWORK, "Network")).toBe("Servers");
    });

    it("is written down where no network is known", async () => {
      const page = await open(bench01(), { "GET /networks": { items: [] } });
      await choose(page, NETWORK, "Address", "Reserved on DHCP");
      expect(labels(page, NETWORK)).not.toContain("Network");
      await write(page, NETWORK, "IP address", " 10.20.0.40 ");
      const [sent] = await cardsSent(page);
      expect([sent!.address, sent!.next_free_on]).toEqual([" 10.20.0.40 ", undefined]);
    });

    it("says which network it is on as it is written, and what empty means there", async () => {
      const page = await open(web01());
      await write(page, NETWORK, "IP address", "192.0.2.1");
      expect(chosen(page, NETWORK, "Network"), "it is not written to the end yet").toBe("Uplink");
      expect(field(page, NETWORK, "Gateway").placeholder).toBe("192.0.2.1");
      await write(page, NETWORK, "IP address", "192.0.2.");
      expect(chosen(page, NETWORK, "Network")).toBe("Uplink");
      await write(page, NETWORK, "IP address", "172.16.0.9");
      expect(chosen(page, NETWORK, "Network")).toBe("None");
      expect(field(page, NETWORK, "Gateway").placeholder).toBe("");
    });

    it("goes with the network, and is there again when that is picked again", async () => {
      const page = await open(web01(), { "GET /networks/2/free?group_id=3&count=1": { items: ["192.0.2.2"] } });
      await choose(page, NETWORK, "Network", "Uplink");
      expect(field(page, NETWORK, "IP address").value).toBe("");
      expect(field(page, NETWORK, "IP address").placeholder).toBe("192.0.2.2");
      await choose(page, NETWORK, "Network", "Servers");
      expect(field(page, NETWORK, "IP address").value).toBe(WEB01.address);
      expect(page.app.find(".nb-save").exists(), "nothing is different").toBe(false);
    });

    it("can’t be had on a network that is full", async () => {
      const page = await open(web01(), { "GET /networks/2/free?group_id=3&count=1": { items: [] } });
      await choose(page, NETWORK, "Network", "Uplink");
      expect(beneath(field(page, NETWORK, "IP address"))).toBe("Uplink has no address left that is free.");
    });

    it("is given up on going back to DHCP, and there again for whoever thinks better of it", async () => {
      const page = await open(web01());
      await choose(page, NETWORK, "Address", "From DHCP");
      const [sent] = await cardsSent(page);
      expect([sent!.address, sent!.fixed, sent!.next_free_on]).toEqual(["", false, undefined]);
      await choose(page, NETWORK, "Address", "Reserved on DHCP");
      await choose(page, NETWORK, "Address", "From DHCP");
      await choose(page, NETWORK, "Address", "Fixed");
      expect(field(page, NETWORK, "IP address").value).toBe(WEB01.address);
    });

    it("comes from DHCP with another gateway, which is not out of sight", async () => {
      const page = await open(bench01({ interfaces: [card({ gateway: "10.20.0.254" })] }));
      expect(field(page, NETWORK, "Gateway").value).toBe("10.20.0.254");
      await write(page, NETWORK, "Gateway", "");
      expect(document.activeElement, "nobody loses the field they are in").toBe(field(page, NETWORK, "Gateway"));
      await choose(page, NETWORK, "Address", "Fixed");
      await choose(page, NETWORK, "Address", "From DHCP");
      expect(labels(page, NETWORK)).toEqual(["Name", "MAC address", "Address"]);
    });
  });

  describe("its interfaces", () => {
    const ENO1 = card({ mac: WEB01.mac, address: WEB01.address, network: ON_SERVERS });
    const ENO2 = card({ name: "eno2", mac: "52:54:00:4a:20:02", primary: false });
    const SECOND = "Second interface";

    it("keep what few need out of sight, until somebody wants it", async () => {
      const page = await open(web01());
      await press(page, NETWORK, "DNS name, VLAN, MTU and IPv6");
      expect(document.activeElement).toBe(field(page, NETWORK, "DNS name"));
      expect(
        tile(page, NETWORK).text().split("Only answer files of your own use it."),
        "of the name and the VLAN",
      ).toHaveLength(3);
      const empty = ["DNS name", "VLAN", "MTU", "IPv6 address", "IPv6 prefix", "IPv6 gateway"];
      expect(empty.map((label) => field(page, NETWORK, label).placeholder)).toEqual([
        "web01.example.net",
        "None",
        "1500",
        "None",
        "64",
        "None",
      ]);
      await write(page, NETWORK, "DNS name", "web01-front.example.net");
      await write(page, NETWORK, "VLAN", "20");
      await write(page, NETWORK, "MTU", "many");
      await write(page, NETWORK, "IPv6 address", "2001:db8::21");
      await write(page, NETWORK, "IPv6 prefix", "48");
      await write(page, NETWORK, "IPv6 gateway", "fe80::1");
      expect(await cardsSent(page)).toEqual([
        {
          name: "eno1",
          mac: WEB01.mac,
          address: WEB01.address,
          fixed: false,
          gateway: "",
          mtu: -1, // the server says that this is none
          dns_name: "web01-front.example.net",
          vlan: 20,
          ipv6_address: "2001:db8::21",
          ipv6_prefix: 48,
          ipv6_gateway: "fe80::1",
          primary: true,
        },
      ]);
    });

    it("show it where it is set", async () => {
      const more = { address: "10.20.0.91", network: ON_SERVERS, fixed: true, vlan: 30, mtu: 9000, ipv6_prefix: 48 };
      const page = await open(web01({ interfaces: [ENO1, { ...ENO2, ...more }] }));
      expect(tile(page, NETWORK).text()).toContain("DNS name, VLAN, MTU and IPv6");
      expect(chosen(page, SECOND, "Address")).toBe("Fixed");
      const set = ["VLAN", "MTU", "IPv6 prefix"].map((label) => field(page, SECOND, label).value);
      expect(set).toEqual(["30", "9000", "48"]);
      expect(field(page, SECOND, "DNS name").placeholder).toBe("None");
    });

    it("show it once somebody else sets it, and for as long as somebody is writing there", async () => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      const page = await open(web01({ interfaces: [ENO1] }));
      page.server.answers[`GET /machines/${WEB01.id}`] = web01({ interfaces: [{ ...ENO1, vlan: 30 }] });
      vi.advanceTimersByTime(10_000);
      await settled();
      expect(field(page, NETWORK, "VLAN").value).toBe("30");
      await write(page, NETWORK, "VLAN", "");
      expect(document.activeElement).toBe(field(page, NETWORK, "VLAN"));
    });

    it("can be more than one, of which it boots over the one that somebody says", async () => {
      const page = await open(web01());
      expect(tile(page, NETWORK).text()).not.toMatch(/Remove|primary/);
      await page.press("Add an interface");
      expect(tiles(page)).toContain(SECOND);
      expect(document.activeElement).toBe(field(page, SECOND, "Name"));
      await write(page, SECOND, "Name", "eno2");
      await write(page, SECOND, "MAC address", "52:54:00:4a:20");
      expect(wrong(page), "it is still being written").toEqual([]);
      await leave();
      expect(wrong(page)).toEqual(["A MAC has six parts, and this has five."]);
      await write(page, SECOND, "MAC address", "52:54:00:4a:20:02");
      expect(wrong(page)).toEqual([]);

      const primary = (title: string): Omit<DOMWrapper<HTMLInputElement>, "exists"> =>
        tile(page, title).get<HTMLInputElement>("input[type=radio]");
      expect([NETWORK, SECOND].map((title) => primary(title).element.checked)).toEqual([true, false]);
      await primary(SECOND).setValue();
      expect((await cardsSent(page)).map(({ name, mac, primary }) => [name, mac, primary])).toEqual([
        ["eno1", WEB01.mac, false],
        ["eno2", "52:54:00:4a:20:02", true],
      ]);
    });

    it("have another primary one when that goes", async () => {
      const page = await open(web01({ interfaces: [ENO1, ENO2, card({ name: "eno3", mac: "", primary: false })] }));
      expect(tiles(page).slice(1, 4)).toEqual([NETWORK, SECOND, "Third interface"]);
      await press(page, NETWORK, "Remove");
      expect(tiles(page).slice(1, 4)).toEqual([NETWORK, SECOND, ABOUT]);
      expect(field(page, NETWORK, "Name").value).toBe("eno2");
      expect(document.activeElement?.textContent.trim()).toBe("Add an interface");
      await press(page, SECOND, "Remove");
      expect((await cardsSent(page)).map(({ name, primary }) => [name, primary])).toEqual([["eno2", true]]);
    });

    it("are not more for one that was added and never filled in", async () => {
      const page = await open(web01());
      await page.press("Add an interface");
      await write(page, ABOUT, "Comment", "Rack 2");
      expect(await save(page)).toEqual({ comment: "Rack 2" });
      expect(tiles(page)).not.toContain(SECOND);
    });

    it("keep what somebody else has made of them meanwhile", async () => {
      const ENO3 = card({ name: "eno3", mac: "52:54:00:4a:20:03", primary: false });
      const IDRAC = card({ name: "idrac", mac: "52:54:00:4a:20:04", primary: false });
      const page = await open(web01({ interfaces: [ENO1, ENO2, ENO3] }));
      await write(page, NETWORK, "Name", "lan0");
      await press(page, NETWORK, "DNS name, VLAN, MTU and IPv6");
      await write(page, NETWORK, "MTU", "9000");
      const [lan0, mtu] = [field(page, NETWORK, "Name"), field(page, NETWORK, "MTU")];
      // One has another address, one is the primary one now, one is gone, and one is new.
      const theirs = [{ ...ENO1, address: "10.20.0.91", primary: false }, { ...ENO2, primary: true }, IDRAC];
      page.server.answers[`GET /machines/${WEB01.id}`] = web01({ interfaces: theirs });
      const saved = [{ ...theirs[0]!, name: "lan0", mtu: 9000 }, theirs[1]!, IDRAC];
      saves(page.server, `/machines/${WEB01.id}`, web01({ interfaces: saved }));
      expect((await cardsSent(page)).map((one) => [one.name, one.address, one.mtu, one.primary])).toEqual([
        ["lan0", "10.20.0.91", 9000, false],
        ["eno2", "", 0, true],
        ["idrac", "", 0, false],
      ]);
      expect(tiles(page).slice(1, 4)).toEqual([NETWORK, SECOND, "Third interface"]);
      expect(page.app.find(".nb-save").exists()).toBe(false);
      expect([field(page, NETWORK, "Name"), field(page, NETWORK, "MTU")]).toEqual([lan0, mtu]);
    });

    it("have the address that is written here, on its own network, whatever somebody else says", async () => {
      const page = await open(web01({ interfaces: [ENO1] }));
      await write(page, NETWORK, "IP address", "192.0.2.2");
      const theirs = { ...ENO1, address: "", network: null, dns_name: "front.example.net" };
      page.server.answers[`GET /machines/${WEB01.id}`] = web01({ interfaces: [theirs] });
      const both = { ...theirs, address: "192.0.2.2", network: { ...ON_SERVERS, id: 2, name: "Uplink" } };
      saves(page.server, `/machines/${WEB01.id}`, web01({ interfaces: [both] }));
      expect(await cardsSent(page)).toEqual([
        expect.objectContaining({ address: "192.0.2.2", fixed: false, dns_name: "front.example.net" }),
      ]);
      expect(chosen(page, NETWORK, "Network")).toBe("Uplink");
    });

    it("are each given another address of the same network", async () => {
      const page = await open(web01({ interfaces: [card({ mac: WEB01.mac }), ENO2] }), {
        [`${FREE}?group_id=3&count=2`]: { items: ["10.20.0.28", "10.20.0.29"] },
      });
      await choose(page, NETWORK, "Address", "Fixed");
      await choose(page, SECOND, "Address", "Fixed");
      const free = [NETWORK, SECOND].map((title) => field(page, title, "IP address").placeholder);
      expect(free).toEqual(["10.20.0.28", "10.20.0.29"]);
    });

    it("have a number where there are more than ten", async () => {
      const many = Array.from({ length: 11 }, (_, i) => card({ name: `eth${i}`, mac: "", primary: i === 0 }));
      const page = await open(web01({ interfaces: many }));
      expect(tiles(page).slice(10, 12)).toEqual(["Tenth interface", "Interface 11"]);
    });
  });

  describe("that the server does not take", () => {
    const MAC = "A MAC has six parts, and this has five.";
    const ADDRESS = "web02 has this one. The next free one is 10.20.0.27.";
    const refused = refuse(422, MAC, { fields: { "interfaces.0.mac": MAC, "interfaces.0.address": ADDRESS } });

    it("says what is wrong at each field, and how much is still to be put right", async () => {
      const page = await open(web01(), {
        [`PATCH /machines/${WEB01.id}`]: refused,
        [`${FREE}?after=${WEB02.address}`]: { items: ["10.20.0.27"] },
      });
      await write(page, NETWORK, "MAC address", "52:54:00:4a:10");
      await write(page, NETWORK, "IP address", WEB02.address);
      expect(note(page), "nobody tried to save it yet").toBe("");
      await page.press("Save");
      expect(note(page)).toBe("Two things need another look before this can be saved.");
      expect(wrong(page)).toEqual([MAC, ADDRESS]);
      expect(document.activeElement).toBe(field(page, NETWORK, "MAC address"));

      await write(page, NETWORK, "MAC address", WEB01.mac);
      expect(note(page)).toBe("One thing needs another look before this can be saved.");
      await write(page, NETWORK, "IP address", "10.20.0.27");
      expect([note(page), wrong(page)]).toEqual(["", []]);
    });

    it("has nothing wrong with it once that is undone", async () => {
      const page = await open(web01(), { [`PATCH /machines/${WEB01.id}`]: refused });
      await write(page, NETWORK, "MAC address", "52:54:00:4a:10");
      await page.press("Save");
      await page.press("Undo");
      expect([note(page), wrong(page)]).toEqual(["", []]);
    });

    it("can be one without a name", async () => {
      const page = await open(web01(), {
        [`PATCH /machines/${WEB01.id}`]: refuse(422, "It needs a name.", { fields: { name: "It needs a name." } }),
      });
      await write(page, ABOUT, "Name", "");
      expect(await save(page)).toEqual({ name: "" });
      expect(beneath(field(page, ABOUT, "Name"))).toBe("It needs a name.");
      expect(document.activeElement).toBe(field(page, ABOUT, "Name"));
    });
  });

  describe("that installs Windows", () => {
    const FOR = "For Windows";
    const WINDOWS = entry(9, "Windows Server 2025", "windows", { method: "wimboot" });
    const EDITIONS = [
      { number: 1, key: "ServerStandardCore", title: "Windows Server 2025 Standard (Server Core)" },
      { number: 2, key: "ServerStandard", title: "Windows Server 2025 Standard (Desktop Experience)" },
    ];
    const FILES = group(9, "File servers", WINDOWS);
    const said = (of: BootEntry | typeof FILES, variables: object = {}): object => ({ ...of, variables });
    const answers = { entry: said(WINDOWS), group: said(FILES), editions: { items: EDITIONS } as unknown };
    const openWith = (one: MachineInFull, more: Partial<typeof answers> = {}): Promise<Opened> => {
      const with_ = { ...answers, ...more };
      return open(one, {
        "GET /boot-entries": { items: [...ENTRIES, WINDOWS] },
        "GET /machines": { items: MACHINES, groups: [...FLEET.groups, FILES] },
        "GET /boot-entries/9": with_.entry,
        "GET /groups/9": with_.group,
        "GET /boot-entries/9/editions": with_.editions,
      });
    };

    it("is asked for an edition only once that is what it boots", async () => {
      const page = await openWith(inFull(KIOSK));
      expect(tiles(page)).not.toContain(FOR);
      await pick(page, "Windows Server 2025");
      expect(tiles(page).slice(0, 3)).toEqual(["What it boots", FOR, NETWORK]);
      expect(chosen(page, FOR, "Edition to install")).toBe("As its boot entry says");
      expect(beneath(field(page, FOR, "Edition to install"))).toBe(
        "That is Windows Server 2025 Standard (Server Core). These two are in the image. Server Core has no desktop.",
      );
      expect(["Product key", "Administrator password"].map((label) => field(page, FOR, label).placeholder)).toEqual([
        "None",
        "None",
      ]);

      await choose(page, FOR, "Edition to install", "Windows Server 2025 Standard (Desktop Experience)");
      expect(beneath(field(page, FOR, "Edition to install"))).toBe(
        "These two are in the image. Server Core has no desktop.",
      );
      await write(page, FOR, "Administrator password", "correct horse battery");
      expect(await save(page)).toEqual({
        boot_entry_id: 9,
        variables: { windows_image: "ServerStandard", windows_admin_password: "correct horse battery" },
      });
    });

    it("hears what comes of its group’s choice, over its boot entry’s", async () => {
      const page = await openWith(inFull(KIOSK), {
        entry: said(WINDOWS, { windows_image: "ServerStandardCore", windows_admin_password: "battery staple" }),
        group: said(FILES, { windows_image: "2", windows_product_key: "TVRH6-WHNXV-R9WG3-9XRFY-MY832" }),
      });
      await choose(page, ABOUT, "Group", "File servers");
      const edition = field(page, FOR, "Edition to install");
      expect(chosen(page, FOR, "Edition to install")).toBe("As its group says");
      expect(beneath(edition)).toContain("That is Windows Server 2025 Standard (Desktop Experience).");
      expect(field(page, FOR, "Product key").placeholder).toBe("The one its group has");
      expect(field(page, FOR, "Administrator password").placeholder).toBe("The one its boot entry has");

      // The key that comes with the group is of the edition that the group has.
      expect(beneath(field(page, FOR, "Product key"))).toBe("");
      await choose(page, FOR, "Edition to install", "Windows Server 2025 Standard (Server Core)");
      expect(beneath(field(page, FOR, "Product key"))).toBe("A key fits only its own edition.");
      await write(page, FOR, "Product key", "12345");
      expect(beneath(field(page, FOR, "Product key"))).toBe("");

      await choose(page, ABOUT, "Group", "No group");
      expect(tiles(page), "Windows was the group’s").not.toContain(FOR);
    });

    it("says when its boot entry asks for an edition that the image has not", async () => {
      const page = await openWith(inFull(KIOSK), { entry: said(WINDOWS, { windows_image: "Education" }) });
      await pick(page, "Windows Server 2025");
      expect(wrong(page)).toEqual(["The image has no such edition. Nothing is installed until you choose another."]);
    });

    it("takes a number where nobody can look into the image", async () => {
      const page = await openWith(inFull(KIOSK), { editions: { items: [] } });
      await pick(page, "Windows Server 2025");
      const edition = field(page, FOR, "Edition to install");
      expect([edition.placeholder, beneath(edition)]).toEqual(["As its boot entry says", "Its number in the image."]);
    });

    it("says nothing of what is above it when that can’t be read", async () => {
      const page = await openWith(inFull(KIOSK), { entry: refuse(500, "The database is busy.") });
      await pick(page, "Windows Server 2025");
      expect(field(page, FOR, "Product key").placeholder).toBe("");
    });

    it("is told at its field what is wrong with what only Windows is told", async () => {
      const key = "windows_product_key is five times five letters and digits, with a hyphen between them.";
      const one = inFull(machine("files01", null, WINDOWS, "ready"), {
        own_choice: true,
        boot_entry: { id: 9, name: WINDOWS.name, method: "wimboot", lacks: [] },
      });
      const page = await openWith(one);
      page.server.answers[`PATCH /machines/${one.id}`] = refuse(422, key, { fields: { variables: key } });
      await write(page, FOR, "Product key", "12345");
      await page.press("Save");
      expect(wrong(page)).toEqual(["This is five times five letters and digits, with a hyphen between them."]);
      expect(told(page)).toEqual({ variables: { windows_product_key: "12345" } });
    });
  });
});

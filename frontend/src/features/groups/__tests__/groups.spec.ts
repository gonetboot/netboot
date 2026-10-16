// SPDX-License-Identifier: Apache-2.0

import type { DOMWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { machineOf } from "@/__tests__/fleet";
import { refuse, saves, signedIn, type Answer } from "@/__tests__/server";
import type { AnswerFile, BootEntry, ItsFile, Machine, MachineEvent } from "@/api/types";
import type { State } from "@/content/states";
import type { GroupInFull } from "@/features/groups/api";
import type { Asked, Fleet } from "@/features/machines/api";
import { useStatusStore } from "@/stores/status";
import { useToastsStore } from "@/stores/toasts";

afterEach(() => vi.useRealTimers());

// ---- what there is on this server

const entry = (id: number, name: string, more: Partial<BootEntry> = {}): BootEntry => ({
  id,
  name,
  slug: name.toLowerCase().replace(/ /g, "-"),
  description: "",
  icon: "debian",
  arch: "x86_64",
  method: "linux",
  lacks: [],
  installs: true,
  template: null,
  reads: "preseed",
  usual_minutes: null,
  machines: [],
  ...more,
});
const DEBIAN = entry(1, "Debian 13", {
  template: { id: 1, name: "debian-preseed", format: "preseed" },
  usual_minutes: 7,
});
const UBUNTU = entry(2, "Ubuntu 24.04", {
  icon: "ubuntu",
  template: { id: 2, name: "ubuntu-autoinstall", format: "cloud-init" },
  reads: "cloud-init",
  usual_minutes: 11,
});
const MEMTEST = entry(3, "Memtest86+ 7", { icon: "memory", method: "iso", installs: false, reads: null });
const RESCUE = entry(4, "Rescue shell", { icon: "rescue", installs: false, reads: null, lacks: ["kernel"] });
const WINDOWS = entry(5, "Windows Server 2025", {
  icon: "windows",
  method: "wimboot",
  template: { id: 3, name: "windows-unattend", format: "unattend" },
  reads: "unattend",
});
const ENTRIES = [DEBIAN, UBUNTU, MEMTEST, RESCUE, WINDOWS];
const WEBS: AnswerFile = { id: 4, name: "web-preseed", format: "preseed" };
const FILES = [DEBIAN.template!, UBUNTU.template!, WEBS, WINDOWS.template!];

let made = 0;
// A machine that boots one of them, by its own choice or its group's.
const boots = (name: string, what: BootEntry, state: State = "installed", more: Partial<Machine> = {}): Machine =>
  machineOf(name, state, {
    id: ++made,
    group_id: 3,
    boot_entry_id: what.id,
    icon: what.icon,
    system: what.name,
    template: what.template && { ...what.template, from: "boot_entry", wrong: "" },
    installs: !!what.template,
    usual_minutes: what.usual_minutes,
    lacks: what.lacks,
    ...more,
  });
const NOTHING = { boot_entry_id: null, icon: "", system: "", installs: false, installed_at: null };
// The answer file that a group has for its machines, as each of them has it.
const answered = (wrong = "", file = WEBS): Partial<Machine> => ({
  template: { ...file, from: "group", wrong } satisfies ItsFile,
  installs: true,
  ...(wrong && { state: "cannot_boot", reason: wrong }),
});
const web = (n: number, what = DEBIAN): Machine[] =>
  Array.from({ length: n }, (_, i) => boots(`web${String(i + 1).padStart(2, "0")}`, what));
const WEB01 = boots("web01", DEBIAN);
const WEB02 = boots("web02", DEBIAN);
const WEB03 = boots("web03", DEBIAN, "installing", { percent: 57, minutes_left: 3 });

const group = (id: number, name: string, more: Partial<GroupInFull> = {}): GroupInFull => ({
  id,
  name,
  description: "",
  boot_entry: null,
  template: null,
  paused: false,
  machines: [],
  cmdline: "",
  variables: {},
  hidden_variables: [],
  created_at: "2000-11-30T20:12:00Z",
  updated_at: "2000-11-30T20:12:00Z",
  ...more,
});
const WEB = group(3, "Web servers", {
  description: "The public front ends",
  boot_entry: { id: 1, name: "Debian 13", icon: "debian" },
  machines: [WEB01, WEB02, WEB03],
  cmdline: "console=ttyS0,115200",
  variables: { disk: "/dev/sda", packages: "htop nginx" },
});
const EMPTY = group(6, "Databases");

const event = (id: number, more: Partial<MachineEvent>): MachineEvent => ({
  id,
  at: "2000-12-24T09:00:00Z",
  kind: "started",
  machine: WEB03,
  mac: "",
  address: "",
  system: "Debian 13",
  person: "",
  detail: "",
  seconds: 0,
  ...more,
});

// ---- how it is opened and read

const ALL = "GET /groups";
const lately = (id: number): string => `GET /events?group_id=${id}&limit=5`;

const open = (address: string, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(address, {
    "GET /auth": signedIn({ role: "operator" }),
    "GET /boot-entries": { items: ENTRIES },
    "GET /templates": { items: FILES },
    [ALL]: { items: [WEB, EMPTY] },
    ...Object.fromEntries([WEB, EMPTY].map((one) => [`${ALL}/${one.id}`, one])),
    ...Object.fromEntries([3, 6].map((id) => [lately(id), { items: [] }])),
    ...more,
  });
const openWeb = (of: Partial<GroupInFull>, more: Record<string, Answer> = {}): Promise<Opened> =>
  open("/groups/web-servers", { [`${ALL}/3`]: { ...WEB, ...of }, ...more });

const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
const texts = (page: Opened, of: string): string[] => page.app.findAll(of).map((one) => plain(one.text()));
const said = (): [string, string?][] =>
  useToastsStore().items.map(({ words, more }) => (more ? [words, more] : [words]));
const bar = (page: Opened): string => (page.app.find(".nb-save").exists() ? page.app.get(".nb-save p").text() : "");
const wrong = (page: Opened, within = "main"): string[] => texts(page, `${within} .invalid-feedback`);
// The machines on the page of a group, without what adds another one.
const inIt = (page: Opened): DOMWrapper<Element>[] =>
  page.app.findAll("main .nb-app").filter((one) => one.text() !== "Add one");
const names = (page: Opened): string[] => inIt(page).map((one) => plain(one.text()));
// What stands in a tile, beneath its title.
function tile(page: Opened, title: string): string {
  const card = page.app.findAll("main .card").find((one) => one.get("h2").text() === title)!;
  return plain(card.text().slice(card.get("header").text().length));
}
async function pick(page: Opened, name: string, within = "main"): Promise<void> {
  const card = page.app.findAll(`${within} .nb-pick`).find((one) => one.get("b").text() === name)!;
  await card.get("input").setValue();
}
async function choose(page: Opened, label: string, option: string): Promise<void> {
  const select = page.field(label) as unknown as HTMLSelectElement;
  select.value = [...select.options].find(({ text }) => text === option)!.value;
  select.dispatchEvent(new Event("change"));
  await settled();
}
const labels = (page: Opened): string[] => page.app.findAll("label").map((label) => label.text());
// What there is to choose, each with the heading that it is under.
const options = (page: Opened, label: string): string[] =>
  [...page.field(label).querySelectorAll("option")].map((option) => {
    const heading = option.closest("optgroup")?.label;
    return heading ? `${heading}: ${plain(option.text)}` : plain(option.text);
  });
const more = async (page: Opened, item: string): Promise<void> => {
  await page.app.get("main .dropdown > button").trigger("click");
  await page.press(item);
};

describe("the groups", () => {
  it("say what their machines boot, and how these are doing", async () => {
    const page = await open("/groups", {
      [ALL]: {
        items: [
          group(1, "Storage", {
            description: "Ceph hosts in rack 3.",
            boot_entry: { id: 2, name: "Ubuntu 24.04", icon: "ubuntu" },
            machines: [
              boots("ceph01", UBUNTU, "stopped"),
              boots("ceph02", UBUNTU, "silent"),
              boots("ceph03", RESCUE, "cannot_boot"),
              boots("ceph04", UBUNTU, "booting"),
              boots("ceph05", UBUNTU, "installing"),
              boots("ceph06", UBUNTU, "own_disk"),
            ],
          }),
          group(2, "Hypervisors", { machines: [boots("pve01", DEBIAN, "ready")] }),
          group(4, "Workers", { machines: ["ready", "ready", "installed"].map((s) => boots("w", DEBIAN, s as State)) }),
          { ...EMPTY, paused: true },
        ],
      },
    });
    expect(
      page.app
        .findAll("main .card")
        .map((one) => [
          ...one.findAll("h2, p").map((words) => plain(words.text())),
          one.findAll(".badge").map((chip) => chip.text()),
        ]),
    ).toEqual([
      ["Storage", "6 machines. Ceph hosts in rack 3.", "Ubuntu 24.04", ["3 stopped", "2 installing"]],
      ["Hypervisors", "1 machine.", "Each decides for itself", ["1 at its next boot"]],
      ["Workers", "3 machines.", "Each decides for itself", ["2 at their next boot", "1 installed"]],
      ["Databases", "No machines yet.", "Each decides for itself", ["Network boot is off"]],
    ]);
    await page.app.get("main .card a").trigger("click");
    await settled();
    expect(page.at()).toBe("/groups/storage");
  });

  it("say which answer file they have for their machines, if that does anything", async () => {
    const [debian, memtest] = [DEBIAN, MEMTEST].map(({ id, name, icon }) => ({ id, name, icon }));
    const page = await open("/groups", {
      [ALL]: {
        items: [
          group(1, "Web", {
            boot_entry: debian,
            template: WEBS,
            machines: [boots("web01", DEBIAN, "ready", answered())],
          }),
          group(2, "Testing", { boot_entry: memtest, template: WEBS, machines: [boots("web02", MEMTEST, "ready")] }),
          group(3, "Later", { template: WEBS }),
        ],
      },
    });
    expect(texts(page, "main .nb-boots")).toEqual([
      "Debian 13, answered by web-preseed",
      "Memtest86+ 7",
      "Each decides for itself, answered by web-preseed",
    ]);
  });

  it("say what they are for while there are none", async () => {
    const page = await open("/groups", { [ALL]: { items: [] } });
    expect(texts(page, ".nb-empty")[0]).toMatch(/^No groups yet A group says what its machines boot/);
    await page.app.get(".nb-empty button").trigger("click");
    expect(page.app.get("dialog h2").text()).toBe("Add a group");
  });

  it("are only looked at by a viewer", async () => {
    const page = await open("/groups", { "GET /auth": signedIn({ role: "viewer" }), [ALL]: { items: [] } });
    expect(page.app.find("main button").exists()).toBe(false);
  });

  it("follow what the machines are doing", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const page = await open("/groups");
    page.server.answers[ALL] = { items: [EMPTY] };
    vi.advanceTimersByTime(10_000);
    await settled();
    expect(page.app.findAll("main .card")).toHaveLength(1);
  });
});

describe("another group", () => {
  const add = async (page: Opened): Promise<void> => {
    await page.app.get("dialog form").trigger("submit");
    await settled();
  };

  it("is shown while it is made, and is in the list then", async () => {
    const page = await open("/groups", { "POST /groups": EMPTY });
    await page.press("Add group");
    expect(document.activeElement).toBe(page.field("Name"));
    const look = (): string => texts(page, ".nb-look")[0]!;
    expect(look()).toBe("A new groupEach of its machines boots what it is set to itself.");
    expect(texts(page, "dialog .nb-pick")).toEqual([
      "Each decidesfor itself",
      "Debian 13",
      "Ubuntu 24.04",
      "Memtest86+ 7",
      "Rescue shellIncomplete",
      "Windows Server 2025",
    ]);
    await page.fill("Name", "Databases");
    for (const [name, says] of [
      ["Memtest86+ 7", "start Memtest86+ 7."],
      ["Rescue shell", "start Rescue shell, once that is finished."],
      ["Ubuntu 24.04", "install Ubuntu 24.04."],
    ]) {
      await pick(page, name!, "dialog");
      expect(look()).toBe(`DatabasesIts machines ${says}`);
    }
    expect(page.app.findAll(".nb-look .nb-of-ubuntu")).toHaveLength(3);

    page.server.answers[ALL] = { items: [EMPTY] };
    await add(page);
    expect(page.server.asked).toHaveBeenCalledWith("POST /groups", {
      name: "Databases",
      description: "",
      boot_entry_id: 2,
      template_id: null,
    });
    expect(said()).toEqual([
      ["Databases is added.", "It has a folder on this page, and is empty until you move machines into it."],
    ]);
    expect([page.app.findAll("main .card").length, page.app.find("dialog").exists()]).toEqual([1, false]);
  });

  it("can be made before there is anything to boot", async () => {
    const page = await open("/groups", { "GET /boot-entries": { items: [] }, "POST /groups": EMPTY });
    await page.press("Add group");
    expect(page.app.get("dialog fieldset").text()).toContain("There is nothing to boot yet.");
    await page.fill("Name", "Databases");
    await page.fill("Description optional", "All of PostgreSQL");
    await add(page);
    expect(page.server.asked).toHaveBeenCalledWith("POST /groups", {
      name: "Databases",
      description: "All of PostgreSQL",
      boot_entry_id: null,
      template_id: null,
    });
  });

  it("can have an answer file of its own", async () => {
    const page = await open("/groups", { "POST /groups": EMPTY });
    await page.press("Add group");
    await page.fill("Name", "Databases");
    const asks = (): boolean => labels(page).includes("Answer file");
    const look = (): string => texts(page, ".nb-look")[0]!;
    expect(asks(), "before it boots anything").toBe(false);
    await pick(page, "Memtest86+ 7", "dialog");
    expect(asks(), "which takes none").toBe(false);

    await pick(page, "Debian 13", "dialog");
    expect(options(page, "Answer file")).toEqual([
      "As the boot entry says: debian-preseed",
      "debian-preseed",
      "web-preseed",
      "For other installers: ubuntu-autoinstall",
      "For other installers: windows-unattend",
    ]);
    expect(page.app.find("dialog a[href]").exists(), "nothing leads away from what is not saved").toBe(false);
    await choose(page, "Answer file", "web-preseed");
    expect(look()).toBe("DatabasesIts machines install Debian 13.");

    await pick(page, "Ubuntu 24.04", "dialog");
    expect(look()).toBe("DatabasesIts machines can’t install Ubuntu 24.04 with that answer file.");
    expect(wrong(page, "dialog")).toEqual([
      "web-preseed is a preseed file, and Ubuntu 24.04 reads a cloud-init file. " +
        "Nothing is installed until that is another one.",
    ]);
    await pick(page, "Each decides", "dialog");
    expect([asks(), wrong(page, "dialog")], "it can still be taken away").toEqual([true, []]);

    await pick(page, "Debian 13", "dialog");
    await add(page);
    expect(page.server.asked).toHaveBeenCalledWith("POST /groups", {
      name: "Databases",
      description: "",
      boot_entry_id: 1,
      template_id: 4,
    });
  });

  it("says what is wrong at each field, or over them", async () => {
    const taken = "There is a group called Web servers already.";
    const page = await open("/groups", {
      "GET /boot-entries": refuse(500, "The database is busy."),
      "POST /groups": refuse(422, `name: ${taken}`, { fields: { name: taken } }),
    });
    await page.press("Add group");
    expect(wrong(page, "dialog"), "what there is to boot can’t be read").toEqual(["The database is busy."]);
    await add(page);
    expect(wrong(page, "dialog")).toEqual([taken, "The database is busy."]);
    expect(document.activeElement).toBe(page.field("Name"));
    expect(page.app.find("dialog [role=alert]").exists()).toBe(false);
    page.server.answers["POST /groups"] = refuse(500, "The database does not answer.");
    await add(page);
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

describe("one group", () => {
  it("has its machines, what they boot, what it adds, and what happened lately", async () => {
    const page = await open("/groups/web-servers", {
      [lately(3)]: {
        items: [
          event(9, {}),
          event(8, { kind: "to_install", person: "alice" }),
          event(4, { kind: "finished", machine: WEB01, seconds: 425 }),
        ],
      },
    });
    expect(document.title).toBe("Web servers · Netboot");
    expect(texts(page, ".nb-hero-words")).toEqual(["Web servers 3 machines. The public front ends."]);
    expect(names(page)).toEqual(["web01", "web02", "web033 min left"]);
    expect(inIt(page).map((one) => one.attributes("href"))).toEqual(
      WEB.machines.map(({ name }) => `/machines/${name}`),
    );
    expect(page.app.get<HTMLInputElement>("main .nb-pick input:checked").element.value).toBe("1");
    expect(page.field("Which disk").value).toBe("/dev/sda");
    expect(page.field("Extra kernel options").value).toBe("console=ttyS0,115200");
    const [, variables] = page.app.findAll("main fieldset");
    expect(variables!.findAll("input").map(({ element }) => element.value)).toEqual(["packages"]);
    expect(texts(page, "main .nb-row-words")).toEqual([
      "web03 Began installing Debian 13",
      "web03 Was asked to install by alice",
      "web01 Finished installing Debian 13, in 7 minutes",
    ]);
  });

  it("leads to all that happened to its machines, and from there back", async () => {
    const all = "GET /events?limit=50&group_id=3";
    const page = await open("/groups/web-servers", {
      [lately(3)]: { items: [event(9, {})] },
      [all]: { items: [event(9, {}), event(4, { machine: WEB01 })], next: null },
      "GET /events?limit=50&group_id=3&kind=stopped": { items: [], next: null },
    });
    await page.app.get('a[href="/groups/web-servers/activity"]').trigger("click");
    await settled();
    expect([page.at(), document.title]).toEqual(["/groups/web-servers/activity", "Web servers · Netboot"]);
    expect(page.app.get(".nb-side [aria-current=page]").text()).toBe("Groups");
    expect(plain(page.app.get(".nb-head-words p").text())).toBe("To the machines in Web servers, kept for 90 days.");
    expect(texts(page, "main .nb-row-words b")).toEqual(["web03", "web01"]);
    expect(texts(page, ".nb-pills a"), "a machine that nobody has added is in none").toEqual([
      "Everything",
      "Installs",
      "Stopped",
    ]);
    await page.app.findAll(".nb-pills a")[2]!.trigger("click");
    await settled();
    expect([page.at(), page.app.get(".nb-nothing").text()]).toEqual([
      "/groups/web-servers/activity?show=stopped",
      "Nothing has stoppedThat goes for the last 90 days.",
    ]);
    await page.app.get("main a.nb-back").trigger("click");
    await settled();
    expect(page.at()).toBe("/groups/web-servers");
  });

  it("says that nothing has happened to its machines", async () => {
    const page = await open("/groups/databases/activity", {
      "GET /events?limit=50&group_id=6": { items: [], next: null },
    });
    expect(plain(page.app.get(".nb-empty").text())).toBe(
      "Nothing has happened yet Every time one of its machines boots, installs or stops, it is written down here.",
    );
  });

  it("is changed, and only that is sent", async () => {
    const page = await open("/groups/web-servers");
    await pick(page, "Ubuntu 24.04");
    await choose(page, "Disk to install onto", "As the boot entry says");
    await page.fill("Description", "");
    expect(bar(page)).toBe("You changed 3 things");
    saves(page.server, "/groups/3", {
      ...WEB,
      description: "",
      boot_entry: { id: 2, name: "Ubuntu 24.04", icon: "ubuntu" },
      variables: { packages: "htop nginx" },
    });
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /groups/3", {
      description: "",
      boot_entry_id: 2,
      variables: { packages: "htop nginx" },
    });
    expect([bar(page), said(), texts(page, ".nb-hero p")]).toEqual(["", [["Saved."]], ["3 machines."]]);
  });

  it("can be changed by whoever was made an operator while it was open", async () => {
    const page = await open("/groups/web-servers", { "GET /auth": signedIn({ role: "viewer" }) });
    expect(page.app.find("main form").exists()).toBe(false);
    page.server.answers["GET /auth"] = signedIn({ role: "operator" });
    await useStatusStore().read(); // which says so, beside every page
    await settled();
    expect(texts(page, "main .nb-pick"), "with all that its machines can boot").toContain("Ubuntu 24.04");
  });

  it("keeps the disk that somebody else has corrected, when its packages are saved", async () => {
    const page = await open("/groups/web-servers");
    const packages = page.app.get<HTMLTextAreaElement>("main .nb-pair textarea");
    await packages.setValue("htop nginx vim");
    const theirs = { disk: "/dev/disk/by-id/nvme-1", packages: "htop nginx" };
    page.server.answers[`${ALL}/3`] = { ...WEB, description: "The front ends", variables: theirs };
    const both = { ...theirs, packages: "htop nginx vim" };
    saves(page.server, "/groups/3", { ...WEB, description: "The front ends", variables: both });
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /groups/3", { variables: both });
    expect([bar(page), page.field("Description").value]).toEqual(["", "The front ends"]);
    expect(page.field("Which disk").value).toBe("/dev/disk/by-id/nvme-1");
    expect(page.app.get("main .nb-pair textarea").element, "whoever writes there is still in it").toBe(
      packages.element,
    );
  });

  it("installs onto the disk that is chosen here, and not onto half of what each of two has chosen", async () => {
    const page = await open("/groups/databases", { [`${ALL}/6`]: { ...EMPTY, variables: { disk_type: "nvme" } } });
    await choose(page, "Disk to install onto", "Its only SCSI or SATA disk");
    page.server.answers[`${ALL}/6`] = { ...EMPTY, variables: { disk: "/dev/nvme1n1", timezone: "UTC" } };
    await page.press("Save");
    expect(page.server.asked).toHaveBeenLastCalledWith("PATCH /groups/6", {
      variables: { disk_type: "scsi", timezone: "UTC" },
    });
  });

  it("is not saved while the server cannot say how it is by now", async () => {
    const page = await open("/groups/web-servers", { "PATCH /groups/3": WEB });
    await page.fill("Name", "Front ends");
    page.server.answers[`${ALL}/3`] = refuse(500, "Something went wrong.");
    await page.press("Save");
    expect(page.server.asked).not.toHaveBeenCalledWith("PATCH /groups/3", expect.anything());
    expect([bar(page), page.field("Name").value]).toEqual(["You changed 1 thing", "Front ends"]);
    expect(said()).toEqual([["It is not saved.", "Something went wrong."]]);
  });

  it("can be told all there is to say of one", async () => {
    const page = await open("/groups/databases", {
      "PATCH /groups/6": (body: unknown) => ({ ...EMPTY, ...(body as object) }),
    });
    await page.fill("Name", "Postgres");
    await page.fill("Description", "Three of them");
    await page.fill("Extra kernel options", "quiet");
    await page.press("Add one");
    const [, variables] = page.app.findAll("main fieldset");
    await variables!.get("input").setValue("timezone");
    await variables!.get("textarea").setValue("UTC");
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /groups/6", {
      name: "Postgres",
      description: "Three of them",
      cmdline: "quiet",
      variables: { timezone: "UTC" },
    });
  });

  it("can leave it to each of its machines what it boots", async () => {
    const page = await open("/groups/web-servers", { "PATCH /groups/3": { ...WEB, boot_entry: null } });
    await pick(page, "Each decides");
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /groups/3", { boot_entry_id: null });
  });

  it("can have an answer file for its machines, in place of the one that they would get", async () => {
    const page = await open("/groups/web-servers");
    const opens = (): string[] =>
      page.app.findAll("main .form-text a").map((link) => `${link.text()} at ${link.attributes("href")}`);
    expect([page.field("Answer file").value, options(page, "Answer file")[0], opens()]).toEqual([
      "0",
      "As the boot entry says: debian-preseed",
      ["Open debian-preseed at /templates/debian-preseed"],
    ]);
    await choose(page, "Answer file", "web-preseed");
    expect([bar(page), opens()]).toEqual(["You changed 1 thing", ["Open web-preseed at /templates/web-preseed"]]);
    saves(page.server, "/groups/3", { ...WEB, template: WEBS });
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /groups/3", { template_id: 4 });
    expect([bar(page), page.field("Answer file").value]).toEqual(["", "4"]);

    await choose(page, "Answer file", "As the boot entry says: debian-preseed");
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /groups/3", { template_id: null });
  });

  it("says what its answer file does for what they boot", async () => {
    const page = await openWeb({ template: WEBS });
    const says = (): string => plain(page.field("Answer file").closest(".nb-with")!.nextElementSibling!.textContent);
    for (const [name, first, said] of [
      ["Debian 13", "As the boot entry says: debian-preseed", "Open web-preseed"],
      ["Memtest86+ 7", "None", "Memtest86+ 7 takes no answer file, so it only starts."],
      ["Each decides", "As their boot entries say", "For each of them whose installer reads it. Open web-preseed"],
    ]) {
      await pick(page, name!);
      expect([options(page, "Answer file")[0], says(), wrong(page)]).toEqual([first, said, []]);
    }
    await pick(page, "Ubuntu 24.04");
    expect(wrong(page)).toEqual([
      "web-preseed is a preseed file, and Ubuntu 24.04 reads a cloud-init file. " +
        "Nothing is installed until that is another one.",
    ]);
    await choose(page, "Answer file", "As the boot entry says: ubuntu-autoinstall");
    expect(wrong(page)).toEqual([]);
    await pick(page, "Memtest86+ 7");
    expect(labels(page), "there is nothing to say any more").not.toContain("Answer file");
  });

  it("is told that its machines stop and ask where nothing answers their installer", async () => {
    const page = await open("/groups/web-servers", { "GET /boot-entries": { items: [{ ...DEBIAN, template: null }] } });
    expect(options(page, "Answer file")[0]).toBe("None: they stop and ask");
    expect(texts(page, "main .form-text a")).toEqual([]);
  });

  it("shows the answer file that it has while the others can’t be read", async () => {
    const page = await openWeb({ template: WEBS }, { "GET /templates": refuse(500, "The database is busy.") });
    expect([page.field("Answer file").value, options(page, "Answer file").at(-1)]).toEqual(["4", "web-preseed"]);
    expect(wrong(page)).toEqual(["The database is busy."]);
  });

  it("names a disk as what it boots does", async () => {
    const variables = { disk: "/dev/nvme0n1" };
    const page = await open("/groups/databases", {
      [`${ALL}/6`]: { ...EMPTY, variables },
      "PATCH /groups/6": (body: unknown) => ({ ...EMPTY, ...(body as object) }),
    });
    expect(page.field("Which disk").value).toBe("/dev/nvme0n1");
    await pick(page, "Windows Server 2025");
    const [, others] = page.app.findAll("main fieldset");
    expect(
      others!.findAll("input").map(({ element }) => element.value),
      "it means nothing to Windows",
    ).toEqual(["disk"]);
    await choose(page, "Disk to install onto", "One I name");
    await page.fill("Which disk", "1");
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /groups/6", {
      boot_entry_id: 5,
      variables: { ...variables, windows_disk: "1" },
    });
  });

  it("says what is wrong at each field", async () => {
    const fields = {
      name: "There is a group called Databases already.",
      cmdline: "This has no more than one line.",
      variables: "timezone is one that this server does not know.",
      boot_entry_id: "This boot entry is not here.",
      description: "This is too long.",
    };
    const page = await open("/groups/web-servers", {
      "PATCH /groups/3": refuse(422, "There is something wrong.", { fields }),
    });
    await page.fill("Name", "databases");
    await page.press("Save");
    expect(wrong(page)).toEqual([
      fields.boot_entry_id,
      fields.cmdline,
      fields.variables,
      fields.name,
      fields.description,
    ]);
    expect(document.activeElement, "the first of them").toBe(page.field("Extra kernel options"));
  });

  it("asks before it is left with something that is not saved", async () => {
    const page = await open("/groups/web-servers");
    await page.fill("Name", "Front ends");
    await page.app.get("a.nb-back").trigger("click");
    await settled();
    expect(page.at()).toBe("/groups/web-servers");
    expect(page.app.find("dialog .nb-folder").exists()).toBe(true);
  });

  it("keeps up with its machines, and not over what somebody is writing", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const page = await open("/groups/web-servers");
    await page.fill("Name", "Front ends");
    page.server.answers[`${ALL}/3`] = { ...WEB, machines: [WEB01] };
    page.server.answers[lately(3)] = { items: [event(1, {})] };
    vi.advanceTimersByTime(10_000);
    await settled();
    expect(names(page)).toEqual(["web01"]);
    expect(texts(page, "main .nb-row-words")).toHaveLength(1);
    expect(page.field("Name").value).toBe("Front ends");
  });

  it("has nobody in it at first, and nothing that happened", async () => {
    const page = await open("/groups/databases");
    expect(texts(page, ".nb-hero-words")).toEqual(["Databases No machines yet."]);
    expect(tile(page, "Its machines")).toBe(
      "Nobody yet. Choose this group for a machine, and its icon is here. Add one",
    );
    expect(tile(page, "Lately")).toBe("Nothing yet. What its machines do is written down here.");
    expect(page.app.find(".nb-tile-head > a").exists(), "where there is nothing more to read").toBe(false);
  });

  it.each([
    ["web-servers", { "Move some out": "/machines?pick=web-servers", "Add one": "/machines?add&group=web-servers" }],
    ["databases", { "Choose this group for a machine": "/machines?pick", "Add one": "/machines?add&group=databases" }],
  ])(
    "leads to where machines are added to it, and where they are picked to go or to come (%s)",
    async (name, where) => {
      const page = await open(`/groups/${name}`);
      const links = page.app.findAll("main a[href^='/machines?']");
      expect(Object.fromEntries(links.map((one) => [plain(one.text()), one.attributes("href")]))).toEqual(where);
    },
  );

  it("says that it can’t tell what happened, and shows the rest", async () => {
    const page = await open("/groups/web-servers", { [lately(3)]: refuse(500, "The database is busy.") });
    expect(tile(page, "Lately")).toBe("The database is busy.");
    expect(page.field("Name").value).toBe("Web servers");
  });

  it("shows what it boots while the rest there is to boot can’t be read", async () => {
    const page = await open("/groups/web-servers", { "GET /boot-entries": refuse(500, "The database is busy.") });
    expect(texts(page, "main .nb-pick")).toEqual(["Each decidesfor itself", "Debian 13"]);
    expect(wrong(page)).toEqual(["The database is busy."]);
  });

  it("does not show all its machines at first when there are very many", async () => {
    const few = await openWeb({ machines: web(60) });
    expect(names(few)).toHaveLength(60);

    const page = await openWeb({ machines: web(1200) });
    expect(names(page).slice(-2)).toEqual(["web24", "+1,176and more"]);
    await page.press("+1,176and more");
    expect(names(page)).toHaveLength(1200);
    expect(document.activeElement!.textContent, "the first that was not there").toBe("web25");
  });

  it("is not there, or not any more", async () => {
    const page = await open("/groups/attic");
    expect(page.app.get("h1").text()).toBe("There is nothing here");
    expect(page.app.get("a.nb-back").attributes("href")).toBe("/groups");
  });

  it("is only read by a viewer, without its secrets", async () => {
    const page = await openWeb(
      { hidden_variables: ["root_password"], paused: true },
      { "GET /auth": signedIn({ role: "viewer" }) },
    );
    expect(page.app.findAll("main :is(button, input, select, textarea, a[href*='?']):not([role=search] *)")).toEqual(
      [],
    );
    expect(tile(page, "What they boot")).toBe("Debian 13");
    expect(page.app.get("main a.nb-row").attributes("href")).toBe("/boot-entries/debian-13");
    expect(texts(page, "main .nb-facts > *")).toEqual([
      "Extra kernel options",
      "console=ttyS0,115200",
      "disk",
      "/dev/sda",
      "packages",
      "htop nginx",
      "root_password",
      "Not shown",
    ]);
    expect(tile(page, "Network boot")).toContain("Until somebody switches it on, they boot from their own disks");
    expect(page.server.asked, "they choose nothing").not.toHaveBeenCalledWith("GET /boot-entries");
  });

  it("tells a viewer which answer file its machines get", async () => {
    const page = await openWeb({ template: WEBS }, { "GET /auth": signedIn({ role: "viewer" }) });
    expect(tile(page, "What they boot")).toBe("Debian 13web-preseed Their answer file");
    expect(page.app.findAll("main a.nb-row")[1]!.attributes("href")).toBe("/templates/web-preseed");
  });

  it("tells a viewer that it says nothing", async () => {
    const page = await open("/groups/databases", { "GET /auth": signedIn({ role: "viewer" }) });
    expect(
      ["Its machines", "What they boot", "What it adds", "Network boot"].map((title) => tile(page, title)),
    ).toEqual(["Nobody yet.", "Each decides for itself", "Nothing.", "They may boot from the network."]);
  });
});

describe("a group whose network boot is off", () => {
  it("is switched off, and its machines are on their own disks", async () => {
    const page = await open("/groups/web-servers");
    saves(page.server, "/groups/3", { ...WEB, paused: true, machines: [WEB01, WEB03] });
    const about = (): string => tile(page, "Network boot");
    expect(about()).toContain("Switch it off during maintenance");
    await page.app.get("main .form-switch input").setValue(false);
    expect(about()).toContain("Until you switch it on");
    expect(page.app.find(".nb-hero .badge").exists(), "it is not saved yet").toBe(false);
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /groups/3", { paused: true });
    expect(texts(page, ".nb-hero .badge")).toEqual(["Network boot is off"]);
    expect(names(page), "what goes on is not stopped by it").toEqual(["web01Own disk", "web033 min left"]);
  });

  it("does not have its machines install, and says why", async () => {
    const page = await openWeb({ paused: true });
    await page.press("Install all again…");
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(said()).toEqual([["Nothing would happen.", "Network boot is off for Web servers. Switch it on first."]]);
  });
});

describe("having all machines of a group install", () => {
  // What the window says: its title, the sentence under it, what will change, and its button.
  interface Window {
    title: string;
    why: string;
    will: string[];
    act: string;
  }
  async function ask(page: Opened): Promise<Window> {
    await page.app.get("main .nb-hero .nb-acts > .btn").trigger("click");
    await settled();
    return {
      title: page.app.get("dialog h2").text(),
      why: page.app.get("dialog p").text(),
      will: page.app.findAll("dialog .nb-will li").map((one) => {
        const what = one.get("b").text();
        return `${what} | ${plain(one.text()).slice(what.length)}`;
      }),
      act: page.app.get("dialog .nb-ask-acts .btn:last-child").text(),
    };
  }
  const button = (page: Opened): string => page.app.get("main .nb-hero .nb-acts > .btn").text();

  it("says before what will come of it", async () => {
    const page = await open("/groups/web-servers");
    expect(button(page)).toBe("Install all again…");
    expect(await ask(page)).toEqual<Window>({
      title: "Install all 3 again?",
      why:
        "Every machine in Web servers installs from the start the next time it boots. " +
        "web03 is installing now, and starts over.",
      will: [
        "Everything on their disks goes | The installers use the whole disk.",
        "They install Debian 13 | With the answer file debian-preseed.",
        "About 7 minutes each | Going by the last ones here.",
        "Then they boot from their own disks | As they do now.",
      ],
      act: "Install all again",
    });
    expect(page.app.find("dialog .btn-danger").exists()).toBe(true);
    expect(page.app.findAll("dialog .nb-folder .nb-ico")).toHaveLength(3);
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("names those that stay as they are", async () => {
    const asked = [...web(2), boots("web03", UBUNTU, "booting"), boots("web04", UBUNTU, "installing")];
    const page = await openWeb({
      machines: [
        ...asked,
        boots("web05", MEMTEST, "own_disk"),
        boots("web06", RESCUE, "cannot_boot"),
        machineOf("web07", "nothing", { ...NOTHING, id: 107 }),
        machineOf("web08", "nothing", { ...NOTHING, id: 108 }),
      ],
    });
    expect(await ask(page)).toEqual<Window>({
      title: "Install 4 of 8 again?",
      why:
        "4 machines in Web servers install from the start the next time they boot. " +
        "web03 and web04 are installing now, and start over.",
      will: [
        "Everything on their disks goes | The installers use the whole disk.",
        "2 install Debian 13 | With the answer file debian-preseed.",
        "2 install Ubuntu 24.04 | With the answer file ubuntu-autoinstall.",
        "About 7 to 11 minutes each | Going by the last ones here.",
        "Then they boot from their own disks | As they do now.",
        "web07 and web08 stay as they are | No boot entry is set.",
        "web05 stays as it is | Memtest86+ 7 only starts, and installs nothing.",
        "web06 stays as it is | Rescue shell is not finished, and can’t be started.",
      ],
      act: "Install 4 again",
    });

    // Whatever has become of the group by now, it is asked of those, and that they install what it says there.
    const changed = { id: asked[1]!.id, name: "web02", why: "It is set to Rescue shell by now." };
    page.server.answers["POST /machines/install"] = { asked: 3, not_asked: [changed] } satisfies Asked;
    await page.press("Install 4 again");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/install", {
      ids: asked.map(({ id }) => id),
      boot_entries: Object.fromEntries(asked.map(({ id }, i) => [id, i < 2 ? DEBIAN.id : UBUNTU.id])),
    });
    expect(said()).toEqual([
      [
        "3 machines install at their next boot.",
        "Restart the others from the network. web02, web05, web06 and 2 more stay as they are.",
      ],
    ]);
  });

  it("names the answer file of each, and whose installer can’t read it", async () => {
    const unread = "web-preseed is a preseed file, and Ubuntu 24.04 reads a cloud-init file.";
    const page = await openWeb({
      machines: [
        ...web(2).map((one) => ({ ...one, ...answered() })),
        boots("web03", DEBIAN),
        boots("web04", UBUNTU, "cannot_boot", answered(unread)),
      ],
    });
    const { title, will } = await ask(page);
    expect([title, will.slice(1, 3), will.at(-1)]).toEqual([
      "Install 3 of 4 again?",
      [
        "2 install Debian 13 | With the answer file web-preseed.",
        "web03 installs Debian 13 | With the answer file debian-preseed.",
      ],
      `web04 stays as it is | ${unread}`,
    ]);
  });

  it("speaks of one machine as of one", async () => {
    const page = await openWeb({ machines: [boots("web01", DEBIAN, "installing", { installed_at: null })] });
    expect(button(page)).toBe("Install it…");
    expect(await ask(page)).toEqual<Window>({
      title: "Install web01?",
      why: "web01 installs from the start the next time it boots. web01 is installing now, and starts over.",
      will: [
        "Everything on its disk goes | The installer uses the whole disk.",
        "It installs Debian 13 | With the answer file debian-preseed.",
        "About 7 minutes | Going by the last ones here.",
        "Then it boots from its own disk | As it does now.",
      ],
      act: "Install it",
    });
  });

  it("does not guess how long it takes, nor what a machine does that is asked already", async () => {
    const page = await openWeb({
      machines: [boots("web01", DEBIAN, "ready"), boots("web02", { ...WINDOWS, id: 5 }), boots("web03", DEBIAN)],
    });
    const { will } = await ask(page);
    expect(will).toEqual([
      "Everything on their disks goes | The installers use the whole disk.",
      "2 install Debian 13 | With the answer file debian-preseed.",
      "web02 installs Windows Server 2025 | With the answer file windows-unattend.",
      "Then they boot from their own disks | ",
    ]);
  });

  it("is for what only starts another question, and wipes nothing", async () => {
    const page = await openWeb({
      machines: web(3, MEMTEST).map((one, i) => ({ ...one, state: i ? "own_disk" : "installing" }) as Machine),
    });
    expect(button(page)).toBe("Start Memtest86+ 7 on all…");
    expect(await ask(page)).toEqual<Window>({
      title: "Start Memtest86+ 7 on all 3?",
      why:
        "Every machine in Web servers starts it the next time it boots. " +
        "web01 is installing now, and gives that up.",
      will: [
        "Nothing on their disks is wiped | What is started installs nothing by itself.",
        "They start Memtest86+ 7 | Only that once.",
        "Then they boot from their own disks | As they do now.",
      ],
      act: "Start all",
    });
    expect(page.app.find("dialog .btn-danger").exists()).toBe(false);
    page.server.answers["POST /machines/start"] = { asked: 3, not_asked: [] } satisfies Asked;
    await page.press("Start all");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/start", expect.anything());
    expect(said()).toEqual([["3 machines start at their next boot.", "Restart them from the network, and it begins."]]);
  });

  it("can start several systems at once", async () => {
    const shell = entry(9, "Shell", { installs: false });
    const page = await openWeb({
      machines: [boots("web01", MEMTEST, "own_disk"), boots("web02", shell, "own_disk")],
    });
    expect(button(page)).toBe("Start what they boot on all…");
    const { title, will } = await ask(page);
    expect(title).toBe("Start what they boot on all 2?");
    expect(will.slice(1, 3)).toEqual([
      "web01 starts Memtest86+ 7 | Only that once.",
      "web02 starts Shell | Only that once.",
    ]);
  });

  it("is not offered where nobody has anything to boot", async () => {
    const page = await openWeb({ machines: [machineOf("web01", "nothing", NOTHING), boots("web02", RESCUE)] });
    expect(page.app.find("main .nb-hero .nb-acts > .btn").exists()).toBe(false);
  });

  it("goes by what is saved, and says so of what is not", async () => {
    const page = await open("/groups/web-servers");
    await pick(page, "Ubuntu 24.04");
    const { will } = await ask(page);
    expect(will.slice(0, 3)).toEqual([
      "What you changed does not count | It is not saved yet.",
      "Everything on their disks goes | The installers use the whole disk.",
      "They install Debian 13 | With the answer file debian-preseed.",
    ]);
  });

  it.each<[Asked, [string, string]]>([
    [
      { asked: 6, not_asked: [] },
      ["6 machines install at their next boot.", "Restart them from the network, and it begins."],
    ],
    [
      { asked: 1, not_asked: [{ id: WEB03.id, name: "web03", why: "It has nothing to boot." }] },
      ["1 machine installs at its next boot.", "Restart the others from the network. web03 stays as it is."],
    ],
    [
      { asked: 1200, not_asked: [] },
      ["1,200 machines install at their next boot.", "Restart them from the network, and it begins."],
    ],
    [
      { asked: 0, not_asked: [{ id: WEB03.id, name: "web03", why: "It has nothing to boot." }] },
      ["No machine was asked.", "What they are set to has changed in the meantime."],
    ],
  ])("says who will (%#)", async (answer, words) => {
    const page = await open("/groups/web-servers", { "POST /machines/install": answer });
    await ask(page);
    page.server.answers[`${ALL}/3`] = { ...WEB, machines: [boots("web01", DEBIAN, "ready")] };
    await page.press("Install all again");
    expect(said()).toEqual([words]);
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(names(page)).toEqual(["web01Next boot"]);
  });

  it("says in the window what goes wrong", async () => {
    const gone = "One of these machines is not here any more.";
    const page = await open("/groups/web-servers", { "POST /machines/install": refuse(404, gone) });
    await ask(page);
    await page.press("Install all again");
    expect(page.app.get("dialog [role=alert]").text()).toBe(gone);
  });

  it("is asked again when starting has become installing in the meantime", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const page = await openWeb({ machines: web(2, MEMTEST) });
    await ask(page);
    page.server.answers[`${ALL}/3`] = WEB;
    vi.advanceTimersByTime(10_000);
    await settled();
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(button(page)).toBe("Install all again…");
  });
});

describe("what else can be done with a group", () => {
  it("is sending its machines to their own disks", async () => {
    const page = await open("/groups/web-servers", { "POST /groups/3/own-disk": undefined });
    page.server.answers[`${ALL}/3`] = { ...WEB, machines: [WEB01] };
    await more(page, "Send all to their own disks");
    expect(page.server.asked).toHaveBeenCalledWith("POST /groups/3/own-disk");
    expect(said()).toEqual([["They boot from their own disks.", "None of them installs until you ask again."]]);
    expect(names(page)).toEqual(["web01"]);

    page.server.answers["POST /groups/3/own-disk"] = refuse(500, "The database is busy.");
    await more(page, "Send all to their own disks");
    expect(said().at(-1)).toEqual(["That did not work.", "The database is busy."]);
  });

  it.each([
    [WEB.machines, "3 machines are still in it. Move them to another group, or take them out.", "Move them…"],
    [[WEB01], "One machine is still in it. Move it to another group, or take it out.", "Move it…"],
  ])("is not deleting it while it has machines (%#)", async (machines, why, move) => {
    const page = await openWeb({ machines });
    await more(page, "Delete…");
    expect(texts(page, "dialog h2, dialog p")).toEqual(["Web servers can’t be deleted yet", why]);
    expect(texts(page, "dialog .nb-app")).toEqual(machines.map(({ name }) => name));
    expect(texts(page, "dialog footer button")).toEqual(["Close", move]);
    await page.press("Close");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  const GROUPS = [WEB, EMPTY].map(({ id, name, boot_entry, template, paused }) => ({
    id,
    name,
    boot_entry,
    template,
    paused,
  }));
  const fleet = (items: Machine[]): Fleet => ({
    items: items.map((one) => ({ ...one, at: null, mac: "", address: "" })),
    groups: GROUPS,
  });

  it("is moving all its machines to another one, so that it can be deleted", async () => {
    const page = await open("/groups/web-servers", {
      "GET /machines": fleet([...WEB.machines, boots("bench01", MEMTEST, "ready", { group_id: null })]),
      "POST /machines/group": undefined,
    });
    await more(page, "Delete…");
    await page.press("Move them…");
    expect(texts(page, "dialog h2")).toEqual(["Move 3 machines to a group"]);
    expect(texts(page, "dialog .nb-pick").slice(0, 2)).toEqual(["Web servers3 machines", "Databases0 machines"]);
    await pick(page, "Databases", "dialog");
    page.server.answers[`${ALL}/3`] = { ...WEB, machines: [] };
    await page.press("Move them");
    expect(page.server.asked).toHaveBeenCalledWith("POST /machines/group", {
      ids: WEB.machines.map(({ id }) => id),
      group_id: 6,
    });
    expect([said(), page.app.find("dialog").exists()]).toEqual([[["3 machines are in Databases."]], false]);
    await more(page, "Delete…");
    expect(texts(page, "dialog h2")).toEqual(["Delete Web servers?"]);
  });

  it("is not moving them when nobody knows where to, or when they are gone", async () => {
    const page = await open("/groups/web-servers", { "GET /machines": refuse(500, "The database is busy.") });
    await more(page, "Delete…");
    await page.press("Move them…");
    expect(said()).toEqual([["That did not work.", "The database is busy."]]);
    expect(texts(page, "dialog h2")).toEqual(["Web servers can’t be deleted yet"]);

    page.server.answers["GET /machines"] = fleet([]);
    page.server.answers[`${ALL}/3`] = { ...WEB, machines: [] };
    await page.press("Move them…");
    expect(texts(page, "dialog h2"), "somebody else has moved them").toEqual(["Delete Web servers?"]);
  });

  it("is deleting it, with whatever was not saved", async () => {
    const page = await open("/groups/databases", { "DELETE /groups/6": undefined });
    expect(texts(page, "main .dropdown-item"), "there is nobody to send anywhere").toEqual(["Delete…"]);
    await page.fill("Name", "Postgres");
    await more(page, "Delete…");
    expect(texts(page, "dialog h2, dialog p, dialog .nb-will li")).toEqual([
      "Delete Databases?",
      "No machine is in it, so none notices.",
      "The group goes, and what it addsThis can’t be undone.",
    ]);
    page.server.answers[ALL] = { items: [WEB] };
    await page.press("Delete");
    expect([page.at(), said()]).toEqual(["/groups", [["Databases is deleted."]]]);
    expect(page.app.findAll("main .card")).toHaveLength(1);
  });

  it("leaves what it boots, and says why when it can’t be deleted", async () => {
    const inIt = "web10 is still in it. Move it to another group, or take it out.";
    const page = await openWeb({ machines: [] }, { "DELETE /groups/3": refuse(409, inIt) });
    await more(page, "Delete…");
    expect(texts(page, "dialog .nb-will li").at(-1)).toBe("Debian 13 staysWhat it boots is not deleted with it.");
    await page.press("Delete");
    expect(page.app.get("dialog [role=alert]").text()).toBe(inIt);
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

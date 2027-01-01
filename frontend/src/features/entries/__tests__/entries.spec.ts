// SPDX-License-Identifier: Apache-2.0

import { afterEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { machineOf } from "@/__tests__/fleet";
import { refuse, saves, signedIn, type Answer } from "@/__tests__/server";
import type { Machine } from "@/api/types";
import type { EntryInFull, EntryRequest } from "@/features/entries/api";
import { useToastsStore } from "@/stores/toasts";
import { pathOf } from "@/utils/slug";

afterEach(() => vi.useRealTimers());

const entry = (id: number, name: string, more: Partial<EntryInFull> = {}): EntryInFull => ({
  id,
  name,
  slug: name.toLowerCase().replace(/ /g, "-"),
  description: "",
  icon: "debian",
  arch: "x86_64",
  method: "linux",
  lacks: [],
  installs: false,
  template: null,
  reads: null,
  usual_minutes: null,
  machines: [],
  kernel: "",
  initrds: [],
  shim: "",
  cmdline: "",
  files: {},
  wimboot_args: "",
  image: "",
  script: "",
  variables: {},
  hidden_variables: [],
  groups: [],
  created_at: "2000-11-30T20:12:00Z",
  updated_at: "2000-11-30T20:12:00Z",
  ...more,
});
let made = 0;
const some = (n: number, group: number | null = null): Machine[] =>
  Array.from({ length: n }, (_, i) => machineOf(`web0${i + 1}`, "installed", { id: ++made, group_id: group }));

const WEB = { id: 1, name: "Web servers" };
const K8S = { id: 2, name: "Kubernetes" };
const DEBIAN = entry(2, "Debian 13", {
  kernel: "/media/debian-13/vmlinuz",
  initrds: ["/media/debian-13/initrd.gz"],
  shim: "/media/debian-13/shim.efi",
  cmdline: "auto=true url={{ autoinstall_url }}",
  template: { id: 1, name: "debian-preseed", format: "preseed" },
  reads: "preseed",
  installs: true,
  variables: { filesystem: "ext4" },
  machines: some(6, WEB.id),
  groups: [WEB],
});
const MEMTEST = entry(5, "Memtest86+ 7", {
  icon: "memory",
  method: "iso",
  image: "/media/memtest.iso",
  machines: some(1),
});
const RESCUE = entry(6, "Rescue shell", { icon: "rescue", lacks: ["kernel"] });
const WINDOWS = entry(7, "Windows Server 2025", {
  icon: "windows",
  method: "wimboot",
  reads: "unattend",
  files: { bcd: "/media/win/bcd", bootmgr: "/media/win/bootmgr" },
  lacks: ["boot.sdi", "boot.wim"],
  variables: { windows_admin_password: "correct horse battery", timezone: "UTC" },
});
const FIRMWARE = entry(8, "Firmware updates", { icon: "firmware", method: "ipxe", script: "#!ipxe\nshell\n" });

const ALL = "GET /boot-entries";
const TEMPLATES = [
  { id: 1, name: "debian-preseed", format: "preseed" },
  { id: 2, name: "windows-unattend", format: "unattend" },
];

const open = (address: string, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(address, {
    "GET /auth": signedIn({ role: "operator" }),
    "GET /templates": { items: TEMPLATES },
    [ALL]: { items: [DEBIAN, MEMTEST, RESCUE, WINDOWS] },
    ...Object.fromEntries([DEBIAN, MEMTEST, RESCUE, WINDOWS, FIRMWARE].map((one) => [`${ALL}/${one.id}`, one])),
    ...Object.fromEntries([DEBIAN, WINDOWS].map((one) => [`${ALL}/${one.id}/editions`, { items: [] }])),
    ...more,
  });

const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
const said = (): [string, string?][] =>
  useToastsStore().items.map(({ words, more }) => (more ? [words, more] : [words]));
const bar = (page: Opened): string => (page.app.find(".nb-save").exists() ? page.app.get(".nb-save p").text() : "");
const labels = (page: Opened, within: string): string[] =>
  page.app.findAll(`${within} :is(label.form-label, legend)`).map((one) => one.text());
const wrong = (page: Opened, within = "main"): string[] =>
  page.app.findAll(`${within} .invalid-feedback`).map((one) => one.text());
async function choose(page: Opened, label: string, option: string): Promise<void> {
  const select = page.field(label) as unknown as HTMLSelectElement;
  select.value = [...select.options].find(({ text }) => text === option)!.value;
  select.dispatchEvent(new Event("change"));
  await settled();
}
const more = async (page: Opened, item: string): Promise<void> => {
  await page.app.get("main .dropdown > button").trigger("click");
  await page.press(item);
};

describe("the boot entries", () => {
  it("say how each boots, what is missing of one, and who boots it", async () => {
    const page = await open("/boot-entries");
    expect(page.app.findAll("main .nb-row").map((row) => plain(row.text()))).toEqual([
      "Debian 13 Kernel and initrd, answered by debian-preseed 6 machines boot it6 machines",
      "Memtest86+ 7 ISO image 1 machine boots it1 machine",
      "Rescue shellIncomplete It has no kernel yet, so no machine can start it Nobody",
      "Windows Server 2025Incomplete It still needs boot.sdi and boot.wim, so no machine can start it Nobody",
    ]);
    await page.app.get("main .nb-row").trigger("click");
    await settled();
    expect(page.at()).toBe("/boot-entries/debian-13");
    expect(document.title).toBe("Debian 13 · Netboot");
  });

  it("say what they are for while there are none", async () => {
    const page = await open("/boot-entries", { [ALL]: { items: [] } });
    expect(plain(page.app.get(".nb-empty").text())).toContain("Add an entry for each system to install");
    await page.app.get(".nb-empty button").trigger("click");
    expect(page.app.get("dialog h2").text()).toBe("Add a boot entry");
  });

  it("are only looked at by a viewer", async () => {
    const page = await open("/boot-entries", { "GET /auth": signedIn({ role: "viewer" }), [ALL]: { items: [] } });
    expect(plain(page.app.get(".nb-empty").text())).toBe(
      "Nothing to boot yet Machines are sent to their own disk until there is something.",
    );
    expect(page.app.find("main button").exists()).toBe(false);
  });

  it("follow what the machines are doing", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const page = await open("/boot-entries");
    page.server.answers[ALL] = { items: [MEMTEST] };
    vi.advanceTimersByTime(10_000);
    await settled();
    expect(page.app.findAll("main .nb-row")).toHaveLength(1);
  });
});

describe("another boot entry", () => {
  const add = async (page: Opened): Promise<void> => {
    await page.app.get("dialog form").trigger("submit");
    await settled();
  };

  it("is asked for what it cannot do without, whichever way it boots", async () => {
    const page = await open("/boot-entries");
    await page.press("Add boot entry");
    expect(document.activeElement).toBe(page.field("Name"));
    const asked: Record<string, string[]> = {};
    for (const card of page.app.findAll("dialog .nb-choice")) {
      await card.get("input").setValue();
      asked[page.app.get(".nb-look p").text()] = labels(page, "dialog").slice(3, -1);
    }
    expect(asked).toEqual({
      "A kernel and an initrd, fetched and started.": ["Kernel", "Initrd"],
      "Windows PE, fetched and started.": ["Files"],
      "Read over the network, like a disc in a drive.": ["Where the image is"],
      "A script of its own.": ["Script"],
    });
    expect(wrong(page, "dialog"), "nothing is wrong before it is sent").toEqual([]);
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("is in the list then", async () => {
    const ubuntu = entry(9, "Ubuntu 24.04", { icon: "ubuntu" });
    const page = await open("/boot-entries", { "POST /boot-entries": ubuntu });
    await page.press("Add boot entry");
    await page.fill("Name", "Ubuntu 24.04 ");
    await choose(page, "Architecture", "aarch64");
    await page.fill("Kernel", "/media/ubuntu/vmlinuz");
    await page.fill("Initrd", " /media/ubuntu/initrd  /media/ubuntu/firmware ");
    await page.app.get("dialog input[value=ubuntu]").setValue();
    expect(page.app.get(".nb-look").text()).toContain("Ubuntu 24.04");
    expect(page.app.find(".nb-look .nb-of-ubuntu").exists()).toBe(true);
    page.server.answers[ALL] = { items: [ubuntu] };
    await add(page);
    expect(page.server.asked).toHaveBeenCalledWith(
      "POST /boot-entries",
      expect.objectContaining<EntryRequest>({
        name: "Ubuntu 24.04 ",
        slug: "",
        icon: "ubuntu",
        arch: "aarch64",
        method: "linux",
        kernel: "/media/ubuntu/vmlinuz",
        initrds: ["/media/ubuntu/initrd", "/media/ubuntu/firmware"],
        template_id: null,
      }),
    );
    expect(said()).toEqual([["Ubuntu 24.04 is added.", "A machine can boot into it now."]]);
    expect([page.at(), page.app.findAll("main .nb-row").length, page.app.find("dialog").exists()]).toEqual([
      "/boot-entries",
      1,
      false,
    ]);
  });

  it("can be finished later, and is told what it has not yet", async () => {
    const page = await open("/boot-entries", { "POST /boot-entries": RESCUE });
    await page.press("Add boot entry");
    await page.fill("Name", "Rescue shell");
    await add(page);
    expect(said()).toEqual([["Rescue shell is added.", "It has no kernel yet."]]);
  });

  it("says what is wrong at each field, or over them", async () => {
    const taken = "There is a boot entry called Debian 13 already.";
    const page = await open("/boot-entries", {
      "POST /boot-entries": refuse(422, `name: ${taken}`, { fields: { name: taken, kernel: "This is no path." } }),
    });
    await page.press("Add boot entry");
    await add(page);
    expect(wrong(page, "dialog")).toEqual([taken, "This is no path."]);
    expect(document.activeElement).toBe(page.field("Name"));
    expect(page.app.find("dialog [role=alert]").exists()).toBe(false);
    page.server.answers["POST /boot-entries"] = refuse(500, "The database does not answer.");
    await add(page);
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
  });
});

describe("one boot entry", () => {
  it("is changed, and only that is sent", async () => {
    const page = await open("/boot-entries/debian-13");
    expect(plain(page.app.get(".nb-hero").text())).toMatch(
      /^Debian 13 ?Ready Kernel and initrd, for x86_64\. 6 machines boot it\./,
    );
    expect(labels(page, "main")).toEqual([
      "How it boots",
      "Kernel",
      "Initrd",
      "Shim",
      "Kernel command line",
      "Name",
      "Stored as",
      "Architecture",
      "Description",
      "Answer file",
      "Disk to install onto",
      "Variables",
    ]);
    await page.fill("Initrd", "/a /b");
    await page.fill("Stored as", "debian");
    await choose(page, "Answer file", "None: it stops and asks");
    await choose(page, "Disk to install onto", "Its only NVMe disk");
    expect(bar(page)).toBe("You changed 4 things");
    const changes = {
      slug: "debian",
      initrds: ["/a", "/b"],
      variables: { disk_type: "nvme", filesystem: "ext4" },
    };
    saves(page.server, "/boot-entries/2", { ...DEBIAN, ...changes, template: null });
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /boot-entries/2", { ...changes, template_id: null });
    expect([bar(page), said()]).toEqual(["", [["Saved."]]]);
  });

  it.each<[string, EntryInFull, Record<string, string>, EntryRequest]>([
    [
      "a kernel",
      DEBIAN,
      { Kernel: "/vmlinuz", Shim: "/s.efi", "Kernel command line": "quiet", Name: "Debian", Description: "For all" },
      { kernel: "/vmlinuz", shim: "/s.efi", cmdline: "quiet", name: "Debian", description: "For all" },
    ],
    ["Windows", WINDOWS, { "Extra wimboot arguments": "gui" }, { wimboot_args: "gui" }],
    ["an image", MEMTEST, { "Where the image is": "/m.iso" }, { image: "/m.iso" }],
    ["a script", FIRMWARE, { Script: "#!ipxe\nexit" }, { script: "#!ipxe\nexit" }],
  ])("has a field for all there is to say about one with %s", async (_, one, written, sent) => {
    const page = await open(`/boot-entries/${pathOf(one.name)}`, {
      [`PATCH /boot-entries/${one.id}`]: { ...one, ...sent },
    });
    for (const [label, words] of Object.entries(written)) await page.fill(label, words);
    await choose(page, "Architecture", "aarch64");
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(`PATCH /boot-entries/${one.id}`, { ...sent, arch: "aarch64" });
  });

  it("asks for something else when it boots in another way", async () => {
    const page = await open("/boot-entries/debian-13");
    await choose(page, "How it boots", "ISO image");
    expect(labels(page, "main").slice(0, 2)).toEqual(["How it boots", "Where the image is"]);
    expect(wrong(page)).toEqual(["It needs one: a path on this server, or a whole address."]);
    await choose(page, "How it boots", "iPXE script");
    expect(wrong(page)).toEqual(["It needs one, which begins with #!ipxe."]);
    expect(page.field("Script").value).toBe("#!ipxe\n");
    await page.fill("Script", "#!ipxe\nshell");
    expect(wrong(page)).toEqual([]);
    await choose(page, "How it boots", "Kernel and initrd");
    expect(page.field("Kernel").value, "what was there is not lost").toBe("/media/debian-13/vmlinuz");
  });

  it("says what it still needs, and what happens until then", async () => {
    const page = await open("/boot-entries/rescue-shell", {
      "PATCH /boot-entries/6": refuse(500, "The database is busy."),
    });
    expect(plain(page.app.get(".nb-hero").text())).toContain("Rescue shellIncomplete");
    expect(plain(page.app.get("main .alert").text())).toBe(
      "It has no kernel yet. A machine that boots into it is sent to its own disk until it has one.",
    );
    expect(wrong(page)).toEqual(["It needs one: a path on this server, or a whole address."]);
    await page.fill("Description", "Looks at what will not start");
    await page.press("Save");
    expect(said(), "that is not why it is not saved").toEqual([["It is not saved.", "The database is busy."]]);
    await page.fill("Kernel", "/media/rescue/vmlinuz");
    expect(wrong(page)).toEqual([]);
  });

  it("has what goes wrong said at its field, before what is missing", async () => {
    const said = "This takes small letters, digits, dots, hyphens and underscores, such as rescue.";
    const page = await open("/boot-entries/rescue-shell", {
      "PATCH /boot-entries/6": refuse(422, `slug: ${said}`, { fields: { slug: said } }),
    });
    await page.fill("Stored as", "Rescue");
    await page.press("Save");
    expect(wrong(page)).toEqual([said]);
    expect(document.activeElement).toBe(page.field("Stored as"));
  });

  it("is for Windows, whose variables have fields of their own", async () => {
    const page = await open("/boot-entries/windows-server-2025", {
      "PATCH /boot-entries/7": (body: unknown) => ({ ...WINDOWS, ...(body as object) }),
    });
    expect(plain(page.app.get("main .alert").text())).toContain("until it has all of them.");
    expect(plain(page.app.get(".nb-hero p").text())).toBe("Windows PE, for x86_64. Nobody boots it yet.");
    const [files, variables] = page.app.findAll("main fieldset");
    const names = (of = files): string[] => of!.findAll("input").map(({ element }) => element.value);
    expect(names()).toEqual(["bootmgr", "bcd", "boot.sdi", "boot.wim"]);
    expect(names(variables)).toEqual(["timezone"]);
    expect(wrong(page)).toEqual(["It still needs boot.sdi and boot.wim."]);
    expect(page.field("Administrator password").value).toBe("correct horse battery");

    await files!.findAll("textarea")[3]!.setValue("/media/win/boot.wim");
    expect(wrong(page)).toEqual(["It still needs boot.sdi."]);
    await page.fill("Edition to install", "2");
    await page.fill("Administrator password", "");
    await variables!.get("textarea").setValue("CET");
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /boot-entries/7", {
      files: {
        bootmgr: "/media/win/bootmgr",
        bcd: "/media/win/bcd",
        "boot.sdi": "",
        "boot.wim": "/media/win/boot.wim",
      },
      variables: { timezone: "CET", windows_image: "2" },
    });

    const key = "windows_product_key is five times five letters and digits, with a hyphen between them.";
    page.server.answers["PATCH /boot-entries/7"] = refuse(422, `variables: ${key}`, { fields: { variables: key } });
    await page.fill("Product key", "12345");
    await page.press("Save");
    expect(wrong(page)).toEqual(["This is five times five letters and digits, with a hyphen between them."]);
    expect(document.activeElement).toBe(page.field("Product key"));
  });

  it("needs one file less for Windows on Arm, where no machine has a BIOS", async () => {
    const page = await open("/boot-entries/windows-server-2025", {
      [`${ALL}/7`]: { ...WINDOWS, arch: "aarch64", files: { bcd: "/media/win/bcd" }, lacks: ["boot.sdi", "boot.wim"] },
    });
    expect(wrong(page)).toEqual(["It still needs boot.sdi and boot.wim."]);
  });

  describe("that installs Windows", () => {
    const EDITIONS = [
      { number: 1, key: "ServerStandardCore", title: "Windows Server 2025 Standard (Server Core)" },
      { number: 2, key: "ServerStandard", title: "Windows Server 2025 Standard (Desktop Experience)" },
    ];
    const files = { bcd: "/w/bcd", bootmgr: "/w/bootmgr", "boot.sdi": "/w/boot.sdi", "boot.wim": "/w/boot.wim" };
    const COMPLETE = { ...WINDOWS, files, lacks: [] };
    const editions = async (items: unknown, windows_image = ""): Promise<Opened> =>
      open("/boot-entries/windows-server-2025", {
        [`${ALL}/7`]: { ...COMPLETE, variables: windows_image ? { windows_image } : {} },
        "GET /boot-entries/7/editions": items,
      });
    const chosen = (page: Opened): string | undefined =>
      (page.field("Edition to install") as unknown as HTMLSelectElement).selectedOptions[0]?.text;
    const told = (page: Opened): string =>
      page.field("Edition to install").parentElement!.lastElementChild!.textContent;

    it("offers what is in its image by name, and installs the first when nobody chooses", async () => {
      const page = await editions({ items: EDITIONS });
      expect([chosen(page), told(page)]).toEqual([
        "Windows Server 2025 Standard (Server Core)",
        "These two are in the image. Server Core has no desktop.",
      ]);
      const variables = { windows_image: "ServerStandard" };
      saves(page.server, "/boot-entries/7", { ...COMPLETE, variables });
      await choose(page, "Edition to install", "Windows Server 2025 Standard (Desktop Experience)");
      await page.press("Save");
      expect(page.server.asked).toHaveBeenCalledWith("PATCH /boot-entries/7", { variables });
      expect(chosen(page)).toBe("Windows Server 2025 Standard (Desktop Experience)");
    });

    it("finds the one that was chosen, by its number too, and says when the image has none such", async () => {
      const server = await editions({ items: EDITIONS }, "2");
      expect(chosen(server)).toBe("Windows Server 2025 Standard (Desktop Experience)");
      server.app.unmount();
      const page = await editions(
        { items: [{ number: 1, key: "Professional", title: "Windows 11 Pro" }] },
        "Education",
      );
      expect(chosen(page)).toBe("Education");
      expect(wrong(page)).toEqual(["The image has no such edition. Nothing is installed until you choose another."]);
      await choose(page, "Edition to install", "Windows 11 Pro");
      expect([wrong(page), told(page)]).toEqual([[], "It is the only one in the image."]);
    });

    it("asks for a number where nobody can look into its image", async () => {
      const page = await editions(refuse(500, "Something went wrong."), "3");
      expect(page.field("Edition to install").value).toBe("3");
      expect(told(page)).toBe("Its number in the image. Without one it is the first.");
    });

    it("moves nothing while its image is being read", async () => {
      const page = await editions(() => new Promise(() => undefined));
      expect([chosen(page), told(page)]).toEqual(["The first in the image", "One of those in the image."]);
    });
  });

  it("keeps the file that somebody else has replaced, when another one is saved", async () => {
    const page = await open("/boot-entries/windows-server-2025");
    await page.app.findAll("main .nb-pairs-long textarea")[0]!.setValue("/media/win/bootmgr.exe");
    const files = { ...WINDOWS.files, bcd: "/media/win/bcd-2", "boot.sdi": "/media/win/boot.sdi" };
    page.server.answers[`${ALL}/7`] = { ...WINDOWS, files };
    await page.press("Save");
    expect(page.server.asked).toHaveBeenLastCalledWith("PATCH /boot-entries/7", {
      files: { ...files, bootmgr: "/media/win/bootmgr.exe", "boot.wim": "" },
    });
  });

  it("has nothing to tell an answer file while there is none", async () => {
    const page = await open("/boot-entries/memtest86-7");
    expect(labels(page, "main").slice(-1)).toEqual(["Answer file"]);
    await choose(page, "Answer file", "debian-preseed");
    expect(labels(page, "main").slice(-3)).toEqual(["Answer file", "Disk to install onto", "Variables"]);
  });

  it("can be a script, which is filled in with variables but asks for no disk", async () => {
    const page = await open("/boot-entries/firmware-updates");
    expect(plain(page.app.get(".nb-hero p").text())).toBe("A script of its own, for x86_64. Nobody boots it yet.");
    expect(page.app.text()).toContain("What is in {{ }} is filled in for each machine.");
    await page.press("Add one");
    await page.app.get("main fieldset input").setValue("channel");
    await page.app.get("main fieldset textarea").setValue("stable");
    const variables = { channel: "stable" };
    saves(page.server, "/boot-entries/8", { ...FIRMWARE, variables });
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /boot-entries/8", { variables });
    expect(labels(page, "main").slice(-2)).toEqual(["Answer file", "Variables"]);
  });

  it("shows what is saved, whatever the way it boots makes of it", async () => {
    const page = await open("/boot-entries/memtest86-7", {
      [`${ALL}/5`]: { ...MEMTEST, variables: { disk_type: "nvme", timezone: "UTC" } },
    });
    expect(labels(page, "main").slice(-3)).toEqual(["Answer file", "Disk to install onto", "Variables"]);
    expect(page.app.findAll<HTMLInputElement>("main fieldset input").map(({ element }) => element.value)).toEqual([
      "timezone",
    ]);
  });

  it("leads to its answer file, or to another that somebody has just chosen", async () => {
    const page = await open("/boot-entries/debian-13");
    const link = (): [string, string?] => {
      const found = page.app.get("main .form-text a");
      return [found.text(), found.attributes("href")];
    };
    expect(link()).toEqual(["Open debian-preseed", "/templates/debian-preseed"]);
    await choose(page, "Answer file", "windows-unattend");
    expect(link()).toEqual(["Open windows-unattend", "/templates/windows-unattend"]);
    await choose(page, "Answer file", "None: it stops and asks");
    expect(page.app.find("main .form-text a").exists()).toBe(false);
  });

  it("says so when its installer can’t read the answer file that it has", async () => {
    const page = await open("/boot-entries/debian-13", { [`${ALL}/2`]: { ...DEBIAN, template: TEMPLATES[1] } });
    expect(wrong(page)).toEqual([
      "windows-unattend is an unattend.xml, and Debian 13 reads a preseed file. " +
        "Nothing is installed until that is another one.",
    ]);
    const others = page.field("Answer file").querySelector("optgroup")!;
    expect([others.label, others.textContent]).toEqual(["For other installers", "windows-unattend"]);
    await choose(page, "Answer file", "debian-preseed");
    expect(wrong(page)).toEqual([]);
  });

  it("keeps its answer file while the others can’t be read", async () => {
    const page = await open("/boot-entries/debian-13", { "GET /templates": refuse(500, "The database is busy.") });
    const select = page.field("Answer file") as unknown as HTMLSelectElement;
    expect(select.selectedOptions[0]!.text).toBe("debian-preseed");
    expect(wrong(page)).toEqual(["The database is busy."]);
  });

  it("is not there, or not any more", async () => {
    const page = await open("/boot-entries/debian-12");
    expect(page.app.get("h1").text()).toBe("There is nothing here");
    expect(page.app.get("a.nb-back").attributes("href")).toBe("/boot-entries");
  });
});

describe("who boots an entry", () => {
  const boots = async (of: Partial<EntryInFull>, role: "operator" | "viewer" = "operator"): Promise<string> => {
    const page = await open("/boot-entries/debian-13", {
      "GET /auth": signedIn({ role }),
      [`${ALL}/2`]: { ...DEBIAN, ...of },
    });
    const tile = page.app.findAll("main .card").find((one) => one.text().startsWith("Who boots it"))!;
    return plain(tile.text().replace(/Who boots it|web\d+/g, ""));
  };

  it.each<[string, Partial<EntryInFull>]>([
    ["All of them through Web servers", { machines: some(6, 1) }],
    ["Through Web servers", { machines: some(1, 1), groups: [WEB, K8S] }],
    ["On its own", { machines: some(1), groups: [] }],
    ["Each on its own", { machines: some(2, 7), groups: [] }],
    ["6 through Web servers, 1 on its own", { machines: [...some(6, 1), ...some(1)] }],
    ["6 through Web servers, 2 on their own", { machines: [...some(6, 1), ...some(2, 7)] }],
    [
      "All of them through Web servers and Kubernetes",
      { machines: [...some(1, 1), ...some(1, 2)], groups: [WEB, K8S] },
    ],
    [
      "All of them through 4 groups",
      {
        machines: [1, 2, 3, 4].flatMap((group) => some(1, group)),
        groups: [WEB, K8S, { id: 3, name: "Storage" }, { id: 4, name: "Hypervisors" }],
      },
    ],
    ["Nobody yet. Choose it for a machine or a group, and its icon is here.", { machines: [], groups: [] }],
    [
      "Nobody yet, though it is set for Web servers. Choose it for a machine or a group, and its icon is here.",
      { machines: [] },
    ],
  ])("is said: %s", async (words, of) => {
    expect(await boots(of)).toBe(words);
  });

  it("is only said to a viewer, who can’t choose it for anybody", async () => {
    expect(await boots({ machines: [], groups: [] }, "viewer")).toBe("Nobody yet.");
  });

  it("is not all shown at first when there are many", async () => {
    const page = await open("/boot-entries/debian-13", { [`${ALL}/2`]: { ...DEBIAN, machines: some(1000, 1) } });
    const shown = (): number => page.app.findAll("main .nb-app").length;
    expect(shown()).toBe(28);
    await page.press("Show all 1,000");
    expect(shown()).toBe(1000);
    await page.press("Show fewer");
    expect(shown()).toBe(28);
  });
});

describe("what a boot entry sends", () => {
  const SENT = { script: { text: "#!ipxe\nboot\n", error: "" }, answers: { text: "d-i a string b\n", error: "" } };
  const at = "POST /boot-entries/2/preview";
  const asIs = {
    name: "Debian 13",
    slug: "debian-13",
    description: "",
    icon: "debian",
    arch: "x86_64",
    method: "linux",
    kernel: "/media/debian-13/vmlinuz",
    initrds: ["/media/debian-13/initrd.gz"],
    shim: "/media/debian-13/shim.efi",
    cmdline: DEBIAN.cmdline,
    template_id: 1,
    variables: { filesystem: "ext4" },
  };

  it("is read before it is saved, as each of its machines would be sent it", async () => {
    const page = await open("/boot-entries/debian-13", { [at]: SENT });
    await page.fill("Kernel command line", "quiet");
    await page.press("See what it sends");
    expect(page.app.get("dialog h2").text()).toBe("What a machine is sent");
    expect(page.app.findAll("dialog li").map((line) => line.text())).toEqual(["#!ipxe", "boot"]);
    const [first] = DEBIAN.machines;
    const now = expect.objectContaining({ ...asIs, cmdline: "quiet" }) as object;
    expect(page.server.asked).toHaveBeenLastCalledWith(at, { machine_id: first!.id, changes: now });
    await page.app.get("dialog select").setValue(0);
    await settled();
    expect(page.server.asked).toHaveBeenLastCalledWith(at, { changes: now });
    await page.app.get("dialog .nb-close").trigger("click");
    expect([page.app.find("dialog").exists(), bar(page)]).toEqual([false, "You changed 1 thing"]);
  });

  it("is not there while something is wrong with a field, which is said there", async () => {
    const wrongs = { fields: { kernel: "This is neither a path nor an address." } };
    const page = await open("/boot-entries/debian-13", { [at]: refuse(422, "kernel: This is neither …", wrongs) });
    await page.fill("Kernel", "vmlinuz");
    await page.press("See what it sends");
    expect([page.app.find("dialog").exists(), wrong(page)]).toEqual([false, [wrongs.fields.kernel]]);
    expect(document.activeElement).toBe(page.field("Kernel"));
    page.server.answers[at] = SENT;
    await page.press("See what it sends");
    expect([page.app.find("dialog").exists(), wrong(page)]).toEqual([true, []]);
  });

  it("is why not, when that is about no field", async () => {
    const page = await open("/boot-entries/debian-13", { [at]: refuse(500, "Something went wrong on the server.") });
    await page.press("See what it sends");
    expect(page.app.get("dialog [role=alert]").text()).toBe("Something went wrong on the server.");
  });

  it.each([
    ["debian-13", "operator", true],
    ["rescue-shell", "operator", false], // which lacks its kernel
    ["debian-13", "viewer", false],
  ])("is there to read (%s, for an %s): %s", async (name, role, there) => {
    const page = await open(`/boot-entries/${name}`, {
      "GET /auth": signedIn({ role: role as "operator" | "viewer" }),
    });
    expect(page.app.findAll("main button").some((one) => one.text() === "See what it sends")).toBe(there);
  });
});

describe("what else can be done with a boot entry", () => {
  it("is a copy of it, with everything that it has", async () => {
    const page = await open("/boot-entries/debian-13", { "POST /boot-entries": entry(9, "Debian 13 copy") });
    page.server.answers[`${ALL}/9`] = entry(9, "Debian 13 copy", { kernel: "/k" });
    await more(page, "Make a copy…");
    expect(page.app.get("dialog h2").text()).toBe("Make a copy of Debian 13");
    expect(plain(page.app.get(".nb-look").text())).toBe("Debian 13 copyWith everything that Debian 13 has.");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.server.asked).toHaveBeenCalledWith(
      "POST /boot-entries",
      expect.objectContaining<EntryRequest>({
        name: "Debian 13 copy",
        slug: "",
        kernel: DEBIAN.kernel,
        initrds: DEBIAN.initrds,
        shim: DEBIAN.shim,
        cmdline: DEBIAN.cmdline,
        template_id: 1,
        variables: DEBIAN.variables,
      }),
    );
    expect([page.at(), page.app.get("h1").text()]).toEqual(["/boot-entries/debian-13-copy", "Debian 13 copyReady"]);
  });

  it("says over the form of a copy what is wrong with something that has no field in it", async () => {
    const page = await open("/boot-entries/debian-13", {
      "POST /boot-entries": refuse(422, "template_id: This template is not here.", {
        fields: { template_id: "This template is not here.", name: "This is too long." },
      }),
    });
    await more(page, "Make a copy…");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.app.get("dialog [role=alert]").text()).toBe("This template is not here.");
    expect(wrong(page, "dialog")).toEqual(["This is too long."]);
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("is another icon, which is saved with the rest", async () => {
    const page = await open("/boot-entries/firmware-updates");
    await more(page, "Choose another icon…");
    await page.app.get("dialog input[value=shell]").setValue();
    await page.press("Done");
    expect(page.app.find(".nb-hero .nb-of-shell").exists()).toBe(true);
    expect(bar(page)).toBe("You changed 1 thing");
    saves(page.server, "/boot-entries/8", { ...FIRMWARE, icon: "shell" });
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /boot-entries/8", { icon: "shell" });
    await more(page, "Choose another icon…");
    await page.app.get("dialog .nb-close").trigger("click");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it.each([
    ["rescue-shell", "The entry goesThis can’t be undone."],
    ["firmware-updates", "The entry and its script goThis can’t be undone."],
  ])("says what goes with it (%s)", async (name, words) => {
    const page = await open(`/boot-entries/${name}`);
    await more(page, "Delete…");
    expect(page.app.get("dialog li").text()).toBe(words);
  });

  it("is to delete it, after which nobody asks about what was changed", async () => {
    const page = await open("/boot-entries/firmware-updates", {
      "DELETE /boot-entries/8": refuse(409, "It is still set for web01."),
    });
    await page.fill("Description", "Not any more");
    await more(page, "Delete…");
    expect(page.app.get("dialog h2").text()).toBe("Delete Firmware updates?");
    await page.press("Delete");
    expect(page.app.get("dialog [role=alert]").text(), "somebody chose it meanwhile").toBe(
      "It is still set for web01.",
    );
    await page.press("Cancel");
    page.server.answers["DELETE /boot-entries/8"] = undefined;
    await more(page, "Delete…");
    await page.press("Delete");
    expect([page.at(), said()]).toEqual(["/boot-entries", [["Firmware updates is deleted."]]]);
  });

  it("is not to delete it while somebody boots it, who are shown", async () => {
    const page = await open("/boot-entries/debian-13");
    await more(page, "Delete…");
    expect(page.app.get("dialog h2").text()).toBe("Debian 13 can’t be deleted yet");
    expect(page.app.get("dialog header p").text()).toBe(
      "One group and its 6 machines boot it. Give them something else first.",
    );
    expect(page.app.findAll("dialog .nb-app").map((one) => one.text())).toEqual([
      "Web serversThe group",
      ...DEBIAN.machines.map(({ name }) => name),
    ]);
    await page.app.get("dialog footer a").trigger("click");
    await settled();
    expect(page.at()).toBe("/groups/web-servers");
  });

  it.each<[string, Partial<EntryInFull>, number]>([
    ["One machine boots it. Give it something else first.", { groups: [], machines: some(1) }, 1],
    ["One group boots it. Give it something else first.", { machines: [] }, 1],
    ["One group and 8 machines boot it. Give them something else first.", { machines: some(8) }, 8],
    [
      "9 groups and one machine boot it. Give them something else first.",
      { groups: Array.from({ length: 9 }, (_, id) => ({ id, name: `Group ${id}` })), machines: some(1) },
      8,
    ],
  ])("says who boots it: %s", async (words, of, pictures) => {
    const page = await open("/boot-entries/debian-13", { [`${ALL}/2`]: { ...DEBIAN, ...of } });
    await more(page, "Delete…");
    expect(page.app.get("dialog header p").text()).toBe(words);
    expect(page.app.findAll("dialog .nb-app")).toHaveLength(pictures);
    await page.press("Close");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

describe("a boot entry to a viewer", () => {
  const look = async (name: string, more: Record<string, Answer> = {}): Promise<Opened> => {
    const page = await open(`/boot-entries/${name}`, { "GET /auth": signedIn({ role: "viewer" }), ...more });
    expect(page.app.find("main :is(form, input, .dropdown):not([role=search] *)").exists()).toBe(false);
    return page;
  };
  const facts = (page: Opened): Record<string, string> =>
    Object.fromEntries(
      page.app.findAll("main dt").map((one) => [one.text(), one.element.nextElementSibling!.textContent!.trim()]),
    );

  it("has all that it is told, and which secrets there are besides", async () => {
    const seen = { variables: { timezone: "UTC" }, hidden_variables: ["ubuntu_pro_token", "windows_admin_password"] };
    const page = await look("windows-server-2025", { [`${ALL}/7`]: { ...WINDOWS, ...seen } });
    expect(facts(page)).toEqual({
      bcd: "/media/win/bcd",
      bootmgr: "/media/win/bootmgr",
      "Stored as": "windows-server-2025",
      Architecture: "x86_64",
      "Answer file": "None: it stops and asks",
      timezone: "UTC",
      ubuntu_pro_token: "Not shown",
      windows_admin_password: "Not shown",
    });
    expect(page.app.findAll("main dt code").map((one) => one.text())).toEqual([
      "timezone",
      "ubuntu_pro_token",
      "windows_admin_password",
    ]);
  });

  it("has what it is for, and what answers for it", async () => {
    const page = await look("debian-13", { [`${ALL}/2`]: { ...DEBIAN, description: "For everything" } });
    expect(page.app.get("main dd a").attributes("href")).toBe("/templates/debian-preseed");
    expect(facts(page)).toMatchObject({
      Kernel: "/media/debian-13/vmlinuz",
      Initrd: "/media/debian-13/initrd.gz",
      Shim: "/media/debian-13/shim.efi",
      "Command line": "auto=true url={{ autoinstall_url }}",
      Description: "For everything",
      "Answer file": "debian-preseed",
      filesystem: "ext4",
    });
  });

  it("has its script, or nothing yet", async () => {
    expect((await look("firmware-updates")).app.get("main .nb-code").text()).toContain("shell");
    expect((await look("rescue-shell")).app.get("main .card").text()).toContain("Nothing yet.");
  });
});

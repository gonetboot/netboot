// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn } from "@/__tests__/server";
import {
  byTemplate,
  inList,
  KEYS,
  KICKSTART,
  open,
  plain,
  ROCKY,
  said,
  snippetOf,
  starterOf,
  templateOf,
} from "@/features/templates/__tests__/files";
import type { Starters } from "@/features/templates/api";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"], now: new Date("2000-10-24T12:00:00Z") });
});
afterEach(() => vi.useRealTimers());

const DEBIAN = templateOf(1, "debian-preseed", {
  format: "preseed",
  system: "debian",
  starter: "debian-preseed",
  boot_entries: ["Debian 13", "Debian 12"].map((name, i) => ({ id: i + 1, name, icon: "debian" })),
  body: "\nd-i debian-installer/locale string en_US.UTF-8\n",
});
const PROXMOX = templateOf(8, "proxmox-answer", { format: "other", system: "proxmox" });
const LIST = "GET /templates";
const SNIPPETS = "GET /snippets";
const VIEWER = { "GET /auth": signedIn({ role: "viewer" }) };

const buttons = (page: Opened, within = "main"): string[] =>
  page.app.findAll(`${within} button`).map((button) => button.text());
const wrong = (page: Opened): string[] => page.app.findAll("dialog .invalid-feedback").map((one) => one.text());
const times = (page: Opened, request: string): number =>
  page.server.asked.mock.calls.filter(([asked]) => asked === request).length;

async function choose(page: Opened, label: string, option: string): Promise<void> {
  const select = page.field(label) as unknown as HTMLSelectElement;
  select.value = [...select.options].find(({ text }) => text === option)!.value;
  select.dispatchEvent(new Event("change"));
  await settled();
}

describe("the templates", () => {
  it("say whose installer reads each, what uses it, and whose it is", async () => {
    const page = await open("/templates", { [LIST]: { items: [DEBIAN, PROXMOX, ROCKY].map(inList) } });
    expect(page.app.findAll(".nb-doc-words").map((card) => plain(card.text()))).toEqual([
      "debian-preseed Preseed, for Debian Debian 13 and Debian 12 use itYours, changed Oct 19",
      "proxmox-answer For Proxmox VE’s installer Nothing uses it yetYours, changed Oct 19",
      "rhel-kickstart Kickstart, for RHEL, Rocky, AlmaLinux and Fedora Rocky Linux 9 uses itAs it came",
    ]);
    expect(page.app.findAll(".nb-doc-page .nb-code-command").map((piece) => piece.text())).toContain("rootpw");
    await page.app.get(".nb-doc a").trigger("click");
    await settled();
    expect(page.at()).toBe("/templates/debian-preseed");
  });

  it("have the picture of what they install, or of whoever reads them", async () => {
    const files = [
      DEBIAN,
      PROXMOX,
      templateOf(9, "suse-15", { format: "autoyast" }),
      templateOf(10, "notes", { format: "other" }),
    ];
    const page = await open("/templates", { [LIST]: { items: files.map(inList) } });
    const pictures = page.app
      .findAll(".nb-doc .nb-ico")
      .map((one) => one.classes().find((name) => name.startsWith("nb-of-")));
    expect(pictures).toEqual(["nb-of-debian", "nb-of-proxmox", "nb-of-opensuse", "nb-of-other"]);
  });

  it("have the snippets beside them, at an address of their own", async () => {
    const page = await open("/templates");
    expect(times(page, SNIPPETS)).toBe(0);
    await page.press("Snippets");
    expect(page.at()).toBe("/templates?show=snippets");
    expect(buttons(page)).toEqual(["Templates", "Snippets", "Starter files", "Add snippet"]);
    await page.press("Templates");
    expect(page.at()).toBe("/templates");
    expect(page.app.findAll(".nb-doc")).toHaveLength(1);
  });

  it("follow what others do with them", async () => {
    const page = await open("/templates");
    page.server.answers[LIST] = { items: [ROCKY, PROXMOX].map(inList) };
    vi.advanceTimersByTime(10_000);
    await settled();
    expect(page.app.findAll(".nb-doc")).toHaveLength(2);
    expect(times(page, SNIPPETS)).toBe(0);
  });

  it("are only looked at by a viewer", async () => {
    const page = await open("/templates", { ...VIEWER, [LIST]: { items: [] } });
    expect(buttons(page)).toEqual(["Templates", "Snippets"]);
    expect(page.app.get(".nb-empty").text()).toContain("it stops at every question");
    expect(times(page, "GET /starters")).toBe(0);
  });
});

describe("a list without a template", () => {
  const none = {
    [LIST]: { items: [] },
    "GET /starters": { templates: [starterOf("alpine-install", "gone")], snippets: [] },
  };

  it("offers the files that Netboot comes with", async () => {
    const page = await open("/templates", { ...none, "POST /starters": {} });
    page.server.answers[LIST] = { items: [inList(ROCKY)] };
    await page.press("Add the 1 starter file");
    expect(page.server.asked).toHaveBeenCalledWith("POST /starters", { names: ["alpine-install"] });
    expect(said()).toEqual([["The starter files are here again."]]);
    expect(page.app.findAll(".nb-doc")).toHaveLength(1);
  });

  it("says why they are not here again", async () => {
    const why = "There is a snippet of your own called find-disk.";
    const page = await open("/templates", { ...none, "POST /starters": refuse(409, why) });
    await page.press("Add the 1 starter file");
    expect(said()).toEqual([["They are not added.", why]]);
  });

  it("offers only to write one where each of these has something in its place", async () => {
    const page = await open("/templates", { [LIST]: { items: [] }, "GET /starters": { templates: [], snippets: [] } });
    expect(buttons(page, ".nb-empty")).toEqual(["Write one"]);
    await page.press("Write one");
    expect(page.app.get("dialog h2").text()).toBe("Add a template");
  });
});

describe("the snippets", () => {
  const show = (...items: object[]): Promise<Opened> => open("/templates?show=snippets", { [SNIPPETS]: { items } });

  it("say what they are for, and what includes them", async () => {
    const entry = { ...byTemplate(2, "Rescue"), kind: "boot_entry" };
    const page = await show(
      KEYS,
      snippetOf(7, "motd", { format: "kickstart" }),
      snippetOf(8, "find-disk", { included_by: [byTemplate(1, "a"), byTemplate(2, "b"), entry] as never }),
      snippetOf(9, "windows-install", { format: "unattend", for_windows: true }),
    );
    expect(page.app.findAll("main .nb-row").map((row) => plain(row.text()))).toEqual([
      "ssh-authorized-keys Puts in the keys that may sign in Any formatIn 1 template",
      "motd KickstartIn nothing yet",
      "find-disk Any formatIn 2 templates and 1 boot entry",
      "windows-install unattend.xmlFor Windows",
    ]);
    await page.app.get("main .nb-row").trigger("click");
    await settled();
    expect(page.at()).toBe("/snippets/ssh-authorized-keys");
  });

  it("say what one is while there are none", async () => {
    const page = await show();
    expect(page.app.get(".nb-empty").text()).toContain("A snippet is a piece that several templates share");
    await page.app.get(".nb-empty button").trigger("click");
    expect(page.app.get("dialog h2").text()).toBe("Add a snippet");
  });

  it("offer nothing to a viewer", async () => {
    const page = await open("/templates?show=snippets", { ...VIEWER, [SNIPPETS]: { items: [] } });
    expect(page.app.find(".nb-empty button").exists()).toBe(false);
  });
});

describe("a new template", () => {
  const PRESEED = { ...KICKSTART, id: "preseed", choices: KICKSTART.choices.slice(0, 1) };
  const known = { "GET /formats/preseed": PRESEED, "GET /formats/other": { id: "other", choices: [], sections: [] } };

  it("is written from a few choices, and opened", async () => {
    const page = await open("/templates", { ...known, "POST /templates": ROCKY });
    await page.press("Add template");
    expect(document.activeElement).toBe(page.field("Name"));
    expect(page.app.get(".nb-look").text()).toContain("A new templateA Preseed that installs onto one disk");
    await page.fill("Name", "rhel-kickstart");
    await choose(page, "Root filesystem", "ext4");
    await page.app.get("dialog input[value=kickstart]").setValue();
    await settled();
    expect(page.app.get(".nb-look").text()).toContain("rhel-kickstartA Kickstart that installs onto one disk");
    expect(page.field("Root filesystem").value, "a choice for another format is none for this one").toBe("xfs");
    await page.app.get("dialog input[type=checkbox]").setValue(false);
    await page.press("Write it");
    expect(page.server.asked).toHaveBeenCalledWith("POST /templates", {
      name: "rhel-kickstart",
      format: "kickstart",
      choices: { filesystem: "xfs", separate_boot: "false" },
    });
    expect(said()).toEqual([["rhel-kickstart is written.", "No machine is sent it until a boot entry uses it."]]);
    expect(page.at()).toBe("/templates/rhel-kickstart");
  });

  it("has nothing to choose where nothing is known of its format", async () => {
    const page = await open("/templates", known);
    await page.press("Add template");
    expect(page.app.findAll("dialog .nb-pick").map((one) => plain(one.text()))).toEqual([
      "DebianPreseed",
      "Red Hat’s familyKickstart",
      "UbuntuCloud-init",
      "openSUSEAutoYaST",
      "Windowsunattend.xml",
      "CoreOS, FlatcarIgnition",
      "AnotherPlain text",
    ]);
    await page.app.get("dialog input[value=other]").setValue();
    await settled();
    expect(page.app.get(".nb-look p").text()).toBe("An empty file, for an installer that reads something else.");
    expect(page.app.find("dialog .nb-soft").exists()).toBe(false);
  });

  it("says what is wrong at its field, or over all of them", async () => {
    const taken = "There is a template called debian-preseed already.";
    const page = await open("/templates", {
      ...known,
      "POST /templates": refuse(422, `name: ${taken}`, {
        fields: { name: taken, filesystem: "There is no such one." },
      }),
    });
    await page.press("Add template");
    await page.press("Write it");
    expect(wrong(page)).toEqual([taken, "There is no such one."]);
    expect(page.app.find("dialog [role=alert]").exists()).toBe(false);
    page.server.answers["POST /templates"] = refuse(500, "The database does not answer.");
    await page.press("Write it");
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("says when what there is to choose can’t be read", async () => {
    const page = await open("/templates", { "GET /formats/preseed": refuse(500, "Something went wrong.") });
    await page.press("Add template");
    expect(page.app.get("dialog [role=alert]").text()).toBe("Something went wrong.");
  });
});

describe("a new snippet", () => {
  it("is empty, and opened to be written", async () => {
    const page = await open("/templates?show=snippets", { "POST /snippets": KEYS });
    await page.press("Add snippet");
    expect(page.app.get(".nb-look b").text()).toBe("A new snippet");
    await page.fill("Name", "ssh-authorized-keys");
    await choose(page, "Format", "Kickstart");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.server.asked).toHaveBeenCalledWith("POST /snippets", {
      name: "ssh-authorized-keys",
      format: "kickstart",
    });
    expect(said()).toEqual([["ssh-authorized-keys is added.", "It is empty, for you to write."]]);
    expect(page.at()).toBe("/snippets/ssh-authorized-keys");
  });

  it("says what is wrong at its field, or over them", async () => {
    const alike = "An include could mean this one or find-disk.";
    const page = await open("/templates?show=snippets", {
      "POST /snippets": refuse(422, `name: ${alike}`, { fields: { name: alike } }),
    });
    await page.press("Add snippet");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(wrong(page)).toEqual([alike]);
    page.server.answers["POST /snippets"] = refuse(500, "The database does not answer.");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

describe("the starter files", () => {
  const starters = (...snippets: Starters["snippets"]): Starters => ({
    templates: [
      starterOf("debian-preseed", "changed", 1),
      starterOf("alpine-install", "gone"),
      starterOf("arch-install", "kept_out", 5),
      starterOf("rhel-kickstart", "here", 3),
    ],
    snippets,
  });
  const show = async (all: Starters, more = {}): Promise<Opened> => {
    const page = await open("/templates", { "GET /starters": all, ...more });
    await page.press("Starter files");
    return page;
  };
  const foot = (page: Opened): string => plain(page.app.get("dialog footer p").text());

  it("are here as they came, changed, deleted, or kept out", async () => {
    const page = await show(starters(starterOf("find-disk", "here", 1), starterOf("motd", "changed", 2)));
    expect(page.app.findAll("dialog .nb-row").map((row) => plain(row.text()))).toEqual([
      "debian-preseed About debian-preseed. Changed hereUse the starter…",
      "alpine-install About alpine-install. DeletedPut it back",
      "arch-install About arch-install. One of yours has its name Open that",
      "rhel-kickstart About rhel-kickstart. Here",
    ]);
    expect(foot(page)).toBe("Their 2 snippets are here too.");
    await page.app.get("dialog .nb-row a").trigger("click");
    await settled();
    expect(page.at()).toBe("/templates/arch-install");
  });

  it("are only put in place of what somebody wrote once they have said so twice", async () => {
    const page = await show(starters(), {
      "GET /starters/debian-preseed": { body: "d-i time/zone string UTC\n" },
      "PATCH /templates/1": DEBIAN,
    });
    await page.press("Use the starter…");
    expect(page.app.get("dialog .nb-row").text()).toContain("What you changed goes");
    expect(document.activeElement?.textContent.trim(), "a second press of the same key is harmless").toBe("Keep mine");
    await page.press("Keep mine");
    expect(document.activeElement?.textContent.trim()).toBe("Use the starter…");
    await page.press("Use the starter…");
    page.server.answers["GET /starters"] = { ...starters(), templates: [starterOf("debian-preseed", "here", 1)] };
    await page.press("Replace");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /templates/1", {
      body: "d-i time/zone string UTC\n",
      format: "preseed",
    });
    expect(said()).toEqual([["It is the starter file again."]]);
    expect(times(page, LIST), "the list behind it is read again").toBe(2);
    expect(document.activeElement?.tagName, "the button is gone, and the window is open").toBe("DIALOG");
    await page.press("Close");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("come back one by one", async () => {
    const page = await show(starters(), { "POST /starters": {} });
    await page.press("Put it back");
    expect(page.server.asked).toHaveBeenCalledWith("POST /starters", { names: ["alpine-install"] });
    expect(said()).toEqual([["alpine-install is here again."]]);
  });

  it("have snippets, which come back together", async () => {
    const gone = [starterOf("find-disk", "gone"), starterOf("wipe-disk", "gone")];
    const page = await show(starters(...gone, starterOf("motd", "here", 1)), { "POST /starters": {} });
    expect(foot(page)).toBe("2 of their 3 snippets are gone. Put them back");
    page.server.answers["GET /starters"] = starters(gone[0]!);
    await page.press("Put them back");
    expect(page.server.asked).toHaveBeenCalledWith("POST /starters", { names: ["find-disk", "wipe-disk"] });
    expect(said()).toEqual([["They are here again."]]);
    expect(foot(page)).toBe("1 of their 1 snippets is gone. Put it back");
    page.server.answers["GET /starters"] = starters(
      starterOf("find-disk", "kept_out", 4),
      starterOf("motd", "here", 1),
    );
    await page.app.get("dialog footer .nb-link").trigger("click");
    await settled();
    expect(foot(page)).toBe("Their 2 snippets are here too, but yours in place of find-disk.");
  });

  it("say why nothing came of it, or why they can’t be read", async () => {
    const why = "There is a template of your own called alpine-install. Give that another name first.";
    const page = await show(starters(), { "POST /starters": refuse(409, why) });
    await page.press("Put it back");
    expect(page.app.get("dialog [role=alert]").text()).toBe(why);
    await page.press("Close");
    page.server.answers["GET /starters"] = refuse(500, "Something went wrong.");
    await page.press("Starter files");
    expect(page.app.get("dialog [role=alert]").text()).toBe("Something went wrong.");
  });
});

// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn } from "@/__tests__/server";
import {
  bar,
  inList,
  marked,
  more,
  open,
  pause,
  plain,
  ROCKY,
  said,
  templateOf,
  textOf,
  write,
} from "@/features/templates/__tests__/files";
import type { TemplateInFull } from "@/features/templates/api";
import { useConnectionStore } from "@/stores/connection";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"], now: new Date("2000-10-24T12:00:00Z") });
});
afterEach(() => vi.useRealTimers());

const FILE = "GET /templates/3";
const SAVE = "PATCH /templates/3";
const savedAs = (more: Partial<TemplateInFull>): TemplateInFull => ({ ...ROCKY, as_it_came: false, ...more });

const chip = (page: Opened): string => page.app.get(".nb-hero .badge").text();
const foot = (page: Opened): string[] => page.app.findAll(".nb-file > footer > *").map((one) => plain(one.text()));
const window_ = (page: Opened): string => plain(page.app.get("dialog h2").text());
const times = (page: Opened, request: string): number =>
  page.server.asked.mock.calls.filter(([asked]) => asked === request).length;
const key = (more: KeyboardEventInit): boolean =>
  window.dispatchEvent(new KeyboardEvent("keydown", { key: "s", ctrlKey: true, cancelable: true, ...more }));

describe("an answer file", () => {
  it("is shown with who uses it and how it is doing", async () => {
    const page = await open("/templates/rhel-kickstart");
    expect(document.title).toBe("rhel-kickstart · Netboot");
    expect(plain(page.app.get(".nb-hero").text())).toContain(
      "rhel-kickstartAs it came Kickstart, for RHEL, Rocky, AlmaLinux and Fedora. Rocky Linux 9 uses it.",
    );
    expect(textOf(page)).toBe(ROCKY.body);
    expect(foot(page)).toEqual([
      "Kickstart with Jinja",
      "Line 1, column 1",
      "Not wrapping",
      "No problems",
      "Saved Oct 19",
    ]);
  });

  it("is saved as somebody has it, and says which one that was made from", async () => {
    const page = await open("/templates/rhel-kickstart");
    await write(page, 3, "keyboard us\n");
    expect([bar(page), chip(page), foot(page).at(-1)]).toEqual([
      "You changed 1 line",
      "Yours once saved",
      "Not saved yet",
    ]);
    expect(marked(page, "changed")).toEqual(["keyboard us"]);
    page.server.answers[SAVE] = savedAs({ body: textOf(page), version: "v2", updated_at: "2000-10-24T12:00:00Z" });
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(SAVE, { body: textOf(page), version: "v1" });
    expect(said()).toEqual([["Saved."]]);
    expect([bar(page), chip(page), foot(page).at(-1)]).toEqual(["", "Yours", "Saved just now"]);
    expect(marked(page, "changed")).toEqual([]);

    await write(page, 1, "# mine\n");
    const mine = textOf(page);
    await page.press("Save");
    expect(page.server.asked).toHaveBeenLastCalledWith(SAVE, { body: mine, version: "v2" });
  });

  it("is saved by the key that does so everywhere", async () => {
    const page = await open("/templates/rhel-kickstart", { [SAVE]: savedAs({ version: "v2" }) });
    expect(key({}), "a browser would keep the page as a file").toBe(false);
    expect(times(page, SAVE), "there is nothing to save").toBe(0);
    expect([key({ ctrlKey: false }), key({ altKey: true }), key({ shiftKey: true }), key({ key: "a" })]).toEqual([
      true,
      true,
      true,
      true,
    ]);
    await write(page, 1, "# mine\n");
    key({ ctrlKey: false, metaKey: true });
    await settled();
    expect(times(page, SAVE)).toBe(1);
    await write(page, 1, "# more\n");
    await page.press("Details");
    key({});
    await settled();
    expect(times(page, SAVE), "not from behind a window").toBe(1);
  });

  it("is sent once, however often somebody says so", async () => {
    let answer: (template: TemplateInFull) => void = () => undefined;
    const page = await open("/templates/rhel-kickstart", {
      [SAVE]: () => new Promise((resolve) => (answer = resolve)),
    });
    await write(page, 1, "# mine\n");
    await page.press("Save");
    key({});
    await settled();
    expect(times(page, SAVE)).toBe(1);
    answer(savedAs({ body: textOf(page) }));
    await settled();
    expect(bar(page)).toBe("");
  });

  it("stays as somebody wrote it when it can’t be saved", async () => {
    const long = "This is longer than a file can be.";
    const page = await open("/templates/rhel-kickstart", {
      [SAVE]: refuse(422, `body: ${long}`, { fields: { body: long } }),
    });
    await write(page, 1, "# mine\n");
    await page.press("Save");
    page.server.answers[SAVE] = refuse(500, "The database does not answer.");
    await page.press("Save");
    expect(said()).toEqual([
      ["It is not saved.", long],
      ["It is not saved.", "The database does not answer."],
    ]);
    expect([bar(page), textOf(page)]).toEqual(["You changed 1 line", `# mine\n${ROCKY.body}`]);
    const undo = page.app.findAll<HTMLElement>(".nb-save button")[0]!;
    undo.element.focus();
    await undo.trigger("click");
    expect([bar(page), textOf(page), chip(page)]).toEqual(["", ROCKY.body, "As it came"]);
    expect(document.activeElement?.id, "the button is gone, and the keyboard stays on the page").toBe("main");
  });

  it("may have come from a system that ends its lines in another way", async () => {
    const page = await open("/templates/rhel-kickstart", { [FILE]: { ...ROCKY, body: "text\r\nreboot\r\n" } });
    expect([textOf(page), bar(page)]).toEqual(["text\nreboot\n", ""]);
  });

  it("is not there any more", async () => {
    const page = await open("/templates/rhel-9", { "GET /templates": { items: [] } });
    expect(page.app.get("main h1").text()).toBe("There is nothing here");
  });

  it("is only read by a viewer", async () => {
    const page = await open("/templates/rhel-kickstart", { "GET /auth": signedIn({ role: "viewer" }) });
    expect(page.app.find(".nb-hero button").exists()).toBe(false);
    expect(page.app.get(".cm-content").attributes()).toMatchObject({ contenteditable: "false", tabindex: "0" });
    expect(page.app.get(".nb-editor > p").text()).toBe("You can read it, and not change it.");
    expect(page.app.findAll(".nb-help .nb-segments button").map((one) => one.text())).toEqual(["Directives", "Checks"]);
  });

  it("goes on in the next line where one is long, for whoever likes that, and in the next file too", async () => {
    let page = await open("/templates/rhel-kickstart");
    await page.press("Not wrapping");
    expect(page.app.find(".cm-lineWrapping").exists()).toBe(true);
    page.app.unmount();
    page = await open("/templates/rhel-kickstart");
    expect(page.app.find(".cm-lineWrapping").exists()).toBe(true);
    await page.press("Wrapping");
    expect(page.app.find(".cm-lineWrapping").exists()).toBe(false);
    expect(foot(page)).toContain("Not wrapping");
  });
});

describe("two people in one file", () => {
  const THEIRS = savedAs({ body: `# theirs\n${ROCKY.body}`, version: "v2" });
  const MINE = `# mine\n${ROCKY.body}`;
  const conflict = async (): Promise<Opened> => {
    const page = await open("/templates/rhel-kickstart", {
      [SAVE]: refuse(409, "This template has been saved since you opened it.", { code: "conflict" }),
    });
    page.server.answers[FILE] = THEIRS;
    await write(page, 1, "# mine\n");
    await page.press("Save");
    return page;
  };

  it("see what the other one has saved, and lose nothing", async () => {
    const page = await conflict();
    expect(window_(page)).toBe("Somebody else has saved it meanwhile");
    expect(page.app.get("dialog .nb-code").text()).toContain("# theirs");
    await page.press("Go on writing");
    expect([page.app.find("dialog").exists(), textOf(page), said()]).toEqual([false, MINE, []]);
    await page.press("Save");
    expect(window_(page), "it is known by now").toBe("Somebody else has saved it meanwhile");
    expect(times(page, SAVE)).toBe(1);
  });

  it("can save over it knowingly", async () => {
    const page = await conflict();
    page.server.answers[SAVE] = savedAs({ body: MINE, version: "v3" });
    await page.press("Save mine over it");
    expect(page.server.asked).toHaveBeenLastCalledWith(SAVE, { body: MINE, version: "v2" });
    expect([page.app.find("dialog").exists(), textOf(page), bar(page), said()]).toEqual([
      false,
      MINE,
      "",
      [["Saved."]],
    ]);
  });

  it("can take what is saved", async () => {
    const page = await conflict();
    await page.press("Take theirs");
    expect([page.app.find("dialog").exists(), textOf(page), bar(page)]).toEqual([false, THEIRS.body, ""]);
  });

  it("are told as soon as the page knows, and what they wrote is still there", async () => {
    const page = await open("/templates/rhel-kickstart");
    await write(page, 4, "timezone UTC\n");
    const mine = textOf(page);
    page.server.answers[FILE] = THEIRS;
    useConnectionStore().returns++; // which has the page read it again
    await settled();
    expect(window_(page)).toBe("Somebody else has saved it meanwhile");
    expect([textOf(page), page.app.get(".nb-file-at").text()]).toEqual([mine, "Line 5, column 1"]);
  });

  it("are told of it when what is saved can’t be read", async () => {
    const page = await open("/templates/rhel-kickstart", {
      [SAVE]: refuse(409, "This template has been saved since you opened it.", { code: "conflict" }),
    });
    page.server.answers[FILE] = refuse(500, "Something went wrong.");
    await write(page, 1, "# mine\n");
    await page.press("Save");
    expect(said()).toEqual([["It is not saved.", "This template has been saved since you opened it."]]);
  });
});

describe("what an answer file is", () => {
  it("is changed and saved together with its text", async () => {
    const page = await open("/templates/rhel-kickstart");
    await page.press("Details");
    expect(page.app.get(".nb-look").text()).toContain(
      "Kickstart, read by the installer of RHEL, Rocky, AlmaLinux, CentOS Stream and Fedora.",
    );
    await page.fill("Name", "servers");
    await page.fill("Comment", "For the racks");
    await page.press("Done");
    expect([bar(page), textOf(page)]).toEqual(["You changed its name and its comment", ROCKY.body]);
    await write(page, 1, "# a\n# b\n");
    expect(bar(page)).toBe("You changed 2 lines, its name and its comment");
    const saved = savedAs({ name: "servers", comment: "For the racks", body: textOf(page), version: "v2" });
    page.server.answers[SAVE] = saved;
    await page.press("Save");
    expect(page.server.asked).toHaveBeenLastCalledWith(SAVE, {
      name: "servers",
      comment: "For the racks",
      body: saved.body,
      version: "v1",
    });
    expect(document.title).toBe("servers · Netboot");
  });

  it("decides how it is read", async () => {
    const page = await open("/templates/rhel-kickstart");
    await page.press("Details");
    const format = page.field("Format") as unknown as HTMLSelectElement;
    format.value = "other";
    format.dispatchEvent(new Event("change"));
    await settled();
    expect(page.app.get(".nb-look").text()).toContain("Read by whatever asks for it.");
    expect(page.app.find(".nb-look .nb-of-other").exists()).toBe(true);
    await page.press("Done");
    await pause();
    expect(foot(page)[0]).toBe("Plain text with Jinja");
    expect(bar(page)).toBe("You changed its format");
    expect(times(page, "POST /formats/other/read")).toBe(1);
  });

  it("has the picture of whoever reads it, before anything uses it", async () => {
    const page = await open("/templates/servers", { "GET /templates/3": templateOf(3, "servers") });
    expect(page.app.find(".nb-hero .nb-sheet.nb-of-rhel").exists()).toBe(true);
    await page.press("Details");
    expect(page.app.find(".nb-look .nb-of-rhel").exists()).toBe(true);
  });

  it("opens again where something about it is wrong", async () => {
    const taken = "There is a template called servers already.";
    const page = await open("/templates/rhel-kickstart", {
      [SAVE]: refuse(422, `name: ${taken}`, { fields: { name: taken } }),
    });
    await page.press("Details");
    await page.fill("Name", "");
    expect(page.app.get(".nb-look b").text()).toBe("A template without a name");
    await page.fill("Name", "servers");
    await page.press("Done");
    await page.press("Save");
    expect(window_(page)).toBe("About this template");
    expect(page.app.get("dialog .invalid-feedback").text()).toBe(taken);
    expect(said()).toEqual([]);
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

describe("a copy of an answer file", () => {
  it("has what is in the editor, which nobody is asked about then", async () => {
    const page = await open("/templates/rhel-kickstart", {
      "POST /templates": templateOf(9, "for-racks"),
      "GET /templates/9": templateOf(9, "for-racks", { body: "text\n" }),
    });
    await write(page, 1, "# mine\n");
    await more(page, "Make a copy…");
    expect(page.field("Name").value).toBe("rhel-kickstart-copy");
    expect(page.app.get(".nb-look").text()).toContain("With what you changed.");
    await page.fill("Name", "for-racks");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.server.asked).toHaveBeenCalledWith("POST /templates", {
      name: "for-racks",
      format: "kickstart",
      comment: ROCKY.comment,
      body: `# mine\n${ROCKY.body}`,
    });
    expect([page.at(), said(), textOf(page), bar(page)]).toEqual([
      "/templates/for-racks",
      [["for-racks is added."]],
      "text\n",
      "",
    ]);
  });

  it("says what is wrong with its name, or what else is", async () => {
    const taken = "There is a template called rhel-kickstart-copy already.";
    const page = await open("/templates/rhel-kickstart", {
      "POST /templates": refuse(422, `name: ${taken}`, { fields: { name: taken } }),
    });
    await more(page, "Make a copy…");
    expect(page.app.get(".nb-look").text()).toContain("The same file under another name.");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.app.get("dialog .invalid-feedback").text()).toBe(taken);
    page.server.answers["POST /templates"] = refuse(500, "The database does not answer.");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    await page.fill("Name", "");
    expect(page.app.get(".nb-look b").text()).toBe("A copy");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

describe("whoever leaves an answer file", () => {
  const lost = (page: Opened): string[] => page.app.findAll("dialog .nb-will li").map((one) => plain(one.text()));
  const leave = async (page: Opened): Promise<void> => {
    void page.router.push("/templates");
    await settled();
  };

  it("is asked when something in it is not saved", async () => {
    const page = await open("/templates/rhel-kickstart");
    await write(page, 3, "keyboard us\n");
    await leave(page);
    expect(plain(page.app.get("dialog").text())).toContain(
      "Leave without saving? You changed rhel-kickstart, and it is not saved.",
    );
    expect(lost(page)).toEqual([
      "1 changed line is lostOn line 3.",
      "The saved file staysMachines go on being sent what was saved on October 19.",
    ]);
    await page.press("Cancel");
    expect(page.at()).toBe("/templates/rhel-kickstart");

    await write(page, 6, "firewall --enabled\n");
    await leave(page);
    expect(lost(page)[0]).toBe("2 changed lines are lostBetween line 3 and line 6.");
    await page.press("Leave");
    expect(page.at()).toBe("/templates");
  });

  it("is told what else would be lost", async () => {
    const page = await open("/templates/rhel-kickstart");
    await page.press("Details");
    await page.fill("Name", "servers");
    await page.press("Done");
    await leave(page);
    expect(lost(page)[0]).toBe("Its name stays as it was");
    await page.press("Cancel");
    await page.press("Details");
    await page.fill("Comment", "");
    await page.press("Done");
    await leave(page);
    expect(lost(page)[0]).toBe("Its name and its comment stay as they were");
  });

  it("is asked by the browser when they close it", async () => {
    const page = await open("/templates/rhel-kickstart");
    const close = (): boolean => window.dispatchEvent(new Event("beforeunload", { cancelable: true }));
    expect(close(), "nothing would be lost").toBe(true);
    await write(page, 1, "# mine\n");
    expect(close()).toBe(false);
  });

  it("is asked nothing when all of it is saved", async () => {
    const page = await open("/templates/rhel-kickstart");
    await leave(page);
    expect(page.at()).toBe("/templates");
  });
});

describe("an answer file that is to go", () => {
  const DELETE = "DELETE /templates/3";
  const unused = (more: Partial<TemplateInFull>): TemplateInFull => ({
    ...ROCKY,
    boot_entries: [],
    written_for: [],
    ...more,
  });
  const ask = async (template: TemplateInFull, answers = {}): Promise<Opened> => {
    const page = await open("/templates/rhel-kickstart", { [FILE]: template, ...answers });
    await more(page, "Delete…");
    return page;
  };
  const will = (page: Opened): string[] => page.app.findAll("dialog .nb-will li").map((one) => plain(one.text()));

  it("stays while a boot entry uses it", async () => {
    const page = await ask(ROCKY);
    expect(window_(page)).toBe("rhel-kickstart can’t be deleted yet");
    expect(plain(page.app.get("dialog").text())).toContain(
      "Rocky Linux 9 uses it. Choose another answer file there first.Rocky Linux 9 A boot entry",
    );
    await page.press("Close");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("leads to all that it is chosen for", async () => {
    const page = await ask({
      ...ROCKY,
      boot_entries: [...ROCKY.boot_entries, { id: 4, name: "Rocky Linux 8", icon: "rocky" }],
      groups: [{ id: 1, name: "Storage" }],
      machines: [{ id: 21, name: "ceph01" }],
    });
    expect(page.app.get("dialog p").text()).toBe(
      "Rocky Linux 9, Rocky Linux 8, Storage and ceph01 use it. Choose another answer file there first.",
    );
    expect(
      page.app.findAll("dialog .nb-row").map((row) => `${plain(row.text())} at ${row.attributes("href")}`),
    ).toEqual([
      "Rocky Linux 9 A boot entry at /boot-entries/rocky-linux-9",
      "Rocky Linux 8 A boot entry at /boot-entries/rocky-linux-8",
      "Storage A group at /groups/storage",
      "ceph01 A machine at /machines/ceph01",
    ]);
  });

  it.each<Partial<TemplateInFull>>([
    { groups: [{ id: 1, name: "Storage" }] },
    { machines: [{ id: 21, name: "ceph01" }] },
  ])("stays also while no boot entry uses it (%j)", async (by) => {
    expect(window_(await ask(unused(by)))).toBe("rhel-kickstart can’t be deleted yet");
  });

  it("goes once somebody has said so, and what was not saved with it", async () => {
    const page = await open("/templates/rhel-kickstart", {
      [FILE]: unused({}),
      [DELETE]: undefined,
      "GET /templates": { items: [] },
    });
    await write(page, 1, "# mine\n");
    await more(page, "Delete…");
    expect(will(page)).toEqual(["The file goes", "It can come back as it cameIt is in the starter files."]);
    await page.app.get("dialog .btn-danger").trigger("click");
    await settled();
    expect(times(page, DELETE)).toBe(1);
    expect([page.at(), said()]).toEqual(["/templates", [["rhel-kickstart is deleted."]]]);
  });

  it("takes along what nobody has elsewhere", async () => {
    let page = await ask(unused({ as_it_came: false }));
    expect(will(page)[0]).toBe("What was changed in it goesThis can’t be undone.");
    page.app.unmount();
    page = await ask(unused({ starter: "", as_it_came: false }), { [DELETE]: refuse(409, "Rocky Linux 9 uses it.") });
    expect(will(page)).toEqual(["The file goesThis can’t be undone."]);
    await page.app.get("dialog .btn-danger").trigger("click");
    await settled();
    expect(page.app.get("dialog [role=alert]").text()).toBe("Rocky Linux 9 uses it.");
  });
});

describe("a starter file that somebody has changed", () => {
  const CHANGED = savedAs({ body: "text\nreboot\n" });
  const START = "Start again from the starter";

  it("can begin again as it came, once that is saved", async () => {
    const page = await open("/templates/rhel-kickstart", {
      [FILE]: CHANGED,
      "GET /starters/rhel-kickstart": { body: ROCKY.body },
    });
    expect(chip(page)).toBe("Yours");
    await more(page, START);
    expect([textOf(page), chip(page)]).toEqual([ROCKY.body, "As it came once saved"]);
    expect(said()).toEqual([
      ["This is the starter’s text.", "Once it is saved, new versions of Netboot keep it up to date."],
    ]);
    page.server.answers[SAVE] = ROCKY;
    await page.press("Save");
    expect(page.server.asked).toHaveBeenLastCalledWith(SAVE, { body: ROCKY.body, version: "v1" });
    expect(chip(page)).toBe("As it came");
  });

  it("says when the starter can’t be had", async () => {
    const page = await open("/templates/rhel-kickstart", {
      [FILE]: CHANGED,
      "GET /starters/rhel-kickstart": refuse(404, "There is no starter file called rhel-kickstart."),
    });
    await more(page, START);
    expect(said()).toEqual([["It is not here.", "There is no starter file called rhel-kickstart."]]);
    expect(bar(page)).toBe("");
  });

  it("is not asked about where it is none, or as it came", async () => {
    for (const template of [ROCKY, templateOf(3, "mine")]) {
      const page = await open(`/templates/${template.name}`, {
        [FILE]: template,
        "GET /templates": { items: [inList(ROCKY)] },
      });
      await page.app.get("main .dropdown > button").trigger("click");
      expect(page.app.findAll("main .dropdown-item").map((item) => item.text())).toEqual(["Make a copy…", "Delete…"]);
      page.app.unmount();
    }
  });
});

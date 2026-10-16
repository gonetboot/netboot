// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn } from "@/__tests__/server";
import {
  editorOf,
  filled,
  KEYS,
  KICKSTART,
  marked,
  open,
  pause,
  PLACE,
  plain,
  problem,
  READ,
  reading,
  ROCKY,
  said,
  snippetOf,
  textOf,
  write,
} from "@/features/templates/__tests__/files";
import type { Edit, Filled } from "@/features/templates/api";
import { useConnectionStore } from "@/stores/connection";

// What is beside an answer file while somebody writes it: what can go into it, what is wrong with it, and what a machine
// would be sent.

beforeEach(() => void vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
afterEach(() => vi.useRealTimers());

const VIEWER = { "GET /auth": signedIn({ role: "viewer" }) };
const PREVIEW = "POST /templates/3/preview";

const beside = (page: Opened): string => plain(page.app.get(".nb-help").text());
const parts = (page: Opened): string[] => page.app.findAll(".nb-part").map((part) => plain(part.text()));
const items = (page: Opened): string[] => page.app.findAll(".nb-items > li").map((item) => plain(item.text()));
const at = (page: Opened): string => page.app.get(".nb-file-at").text();
const times = (page: Opened, request: string): number =>
  page.server.asked.mock.calls.filter(([asked]) => asked === request).length;

// button is one by what it is called, which is more than it shows where several look alike.
async function button(page: Opened, name: string, detail = 1): Promise<void> {
  const found = page.app.findAll("button").find((one) => (one.attributes("aria-label") ?? plain(one.text())) === name);
  if (!found) throw new Error(`there is no button ${name} in: ${beside(page)}`);
  (found.element as HTMLElement).focus();
  found.element.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail }));
  await settled();
}
async function find(page: Opened, words: string): Promise<void> {
  await page.app.get(".nb-beside .nb-find input").setValue(words);
  await page.app.get(".nb-beside .nb-find input").trigger("keydown", { key: "Enter" });
}
const edit = (line: number, ...lines: string[]): Edit => ({ line, remove: 0, lines, found: line });

describe("the directives", () => {
  it("say which of them the file has, and where", async () => {
    const page = await open("/templates/rhel-kickstart");
    expect(parts(page)).toEqual(["Install mode and source1 of 2", "Accounts1 of 2", "Snippets1"]);
    expect(items(page)).toEqual([
      "Install without a graphical installerNobody is watching it. Line 1",
      "Reboot when it finishesWithout it the installer waits.Add",
    ]);
    await button(page, "Accounts1 of 2");
    expect(items(page)).toEqual([
      "Lock the root passwordFor a machine reached by key only. Line 4",
      "An unprivileged accountOne local account.Add",
    ]);
    await button(page, "Accounts1 of 2");
    expect(items(page)).toEqual([]);
  });

  it("lead to their lines, and take the keyboard along of whoever has come by it", async () => {
    const page = await open("/templates/rhel-kickstart");
    await button(page, "Accounts1 of 2");
    await button(page, "Line 4");
    expect([at(page), editorOf(page).hasFocus]).toEqual(["Line 4, column 1", false]);
    await button(page, "Install mode and source1 of 2");
    await button(page, "Line 1", 0);
    expect([at(page), editorOf(page).hasFocus]).toEqual(["Line 1, column 1", true]);
  });

  it("are found by what they are called, and by what they are about", async () => {
    const page = await open("/templates/rhel-kickstart");
    await find(page, "LOCAL account");
    expect(parts(page)).toEqual(["Accounts1 of 2"]);
    expect(items(page)).toEqual(["An unprivileged accountOne local account.Add"]);
    await find(page, "keys");
    expect(parts(page)).toEqual(["Snippets1"]);
    await find(page, "bees");
    expect(beside(page)).toContain("Nothing here is about “bees”.");
    await find(page, "installer");
    await button(page, "Install mode and source1 of 2");
    expect([page.app.get<HTMLInputElement>(".nb-beside .nb-find input").element.value, items(page).length]).toEqual([
      "",
      2,
    ]);
  });

  it("go into the file at once, where there is nothing to say about them", async () => {
    const page = await open("/templates/rhel-kickstart", { [PLACE]: edit(2, "reboot") });
    await button(page, "Add Reboot when it finishes");
    expect(page.server.asked).toHaveBeenCalledWith(PLACE, { body: ROCKY.body, directive: "reboot" });
    expect(textOf(page)).toBe(ROCKY.body.replace("text\n", "text\nreboot\n"));
    expect([at(page), marked(page, "changed")]).toEqual(["Line 2, column 1", ["reboot"]]);
    expect(page.app.get(".nb-file > [role=status]").text()).toBe("It is on line 2 now.");
    expect(times(page, READ), "what is known of the text is of this one").toBe(2);
    expect(items(page)[1]).toBe("Reboot when it finishesWithout it the installer waits. Line 2");
    expect(document.activeElement?.textContent.trim(), "it is where the button was").toBe("Line 2");
  });

  it("ask first where there is something to say, and show where they go", async () => {
    const page = await open("/templates/rhel-kickstart", { [PLACE]: edit(5, "user --name=admin") });
    await button(page, "Accounts1 of 2");
    await button(page, "Add An unprivileged account");
    expect([page.field("Username").value, at(page)]).toEqual(["admin", "Line 5, column 1"]);
    expect(document.activeElement).toBe(page.field("Username"));
    await page.fill("Username", "ops");
    await page.app.get(".nb-items [type=checkbox]").setValue(false);
    await page.press("Insert at line 5");
    expect(page.server.asked).toHaveBeenLastCalledWith(READ, { body: textOf(page) });
    expect(page.server.asked).toHaveBeenCalledWith(PLACE, {
      body: ROCKY.body,
      directive: "user",
      values: { name: "ops", sudo: "false" },
    });
    expect(textOf(page)).toContain("rootpw --lock\nuser --name=admin\n");
    expect(page.app.find(".nb-item-form").exists()).toBe(false);
  });

  it("say what is wrong with what was said about them", async () => {
    const page = await open("/templates/rhel-kickstart", { [PLACE]: edit(5, "user") });
    await button(page, "Accounts1 of 2");
    await button(page, "Add An unprivileged account");
    const wrong = "A username has no spaces.";
    page.server.answers[PLACE] = refuse(422, `name: ${wrong}`, { fields: { name: wrong } });
    await page.press("Insert at line 5");
    expect(page.app.get(".nb-item-form .invalid-feedback").text()).toBe(wrong);
    page.server.answers[PLACE] = refuse(422, "This text can’t be read.");
    await page.press("Insert at line 5");
    expect(page.app.get(".nb-item-form [role=alert]").text()).toBe("This text can’t be read.");
    await page.press("Cancel");
    expect([page.app.find(".nb-item-form").exists(), textOf(page)]).toEqual([false, ROCKY.body]);
  });

  it("can be asked for before anybody knows where they go, and again where there can be several", async () => {
    const page = await open("/templates/rhel-kickstart", {
      [PLACE]: refuse(500, "Something went wrong."),
      "GET /templates/3": { ...ROCKY, body: "user --name=admin\nrootpw --lock\n" },
    });
    await button(page, "Accounts2 of 2");
    await button(page, "An unprivileged accountOne local account.");
    page.server.answers[PLACE] = edit(2, "user --name=ops");
    await page.press("Insert");
    expect(textOf(page)).toBe("user --name=admin\nuser --name=ops\nrootpw --lock\n");
    await button(page, "Lock the root passwordFor a machine reached by key only.");
    expect(page.app.find(".nb-item-form").exists(), "there is one, and it can’t have another").toBe(false);
  });

  it("are asked about again when somebody has written on meanwhile", async () => {
    const page = await open("/templates/rhel-kickstart");
    const answers: ((edit: Edit) => void)[] = [];
    page.server.answers[PLACE] = () => new Promise((resolve) => answers.push(resolve));
    await button(page, "Add Reboot when it finishes");
    await write(page, 1, "# mine\n");
    const now = textOf(page);
    answers[0]!(edit(2, "reboot"));
    await settled();
    expect(textOf(page), "that was about another text").toBe(now);
    expect(page.server.asked).toHaveBeenLastCalledWith(PLACE, { body: now, directive: "reboot" });
    answers[1]!(edit(3, "reboot"));
    await settled();
    expect(textOf(page).split("\n").slice(0, 3)).toEqual(["# mine", "text", "reboot"]);
  });

  it("say so when they can’t go in", async () => {
    const page = await open("/templates/rhel-kickstart", { [PLACE]: refuse(422, "This text can’t be read.") });
    await button(page, "Add Reboot when it finishes");
    expect(said()).toEqual([["It is not in the file.", "This text can’t be read."]]);
  });

  it("are only read by a viewer", async () => {
    const page = await open("/templates/rhel-kickstart", VIEWER);
    expect(items(page)[1]).toBe("Reboot when it finishesWithout it the installer waits.");
    await button(page, "Reboot when it finishesWithout it the installer waits.");
    expect(page.app.find(".nb-item-form").exists()).toBe(false);
    await button(page, "Snippets1");
    expect(items(page)).toEqual(["ssh-authorized-keysPuts in the keys that may sign in Line 7"]);
    expect(beside(page)).not.toContain("Each goes in where the cursor is.");
  });

  it("say when nobody knows them", async () => {
    const page = await open("/templates/rhel-kickstart", {
      "GET /formats/kickstart": refuse(500, "Something went wrong."),
    });
    expect(page.app.get(".nb-help [role=alert]").text()).toBe("Something went wrong.");
  });
});

describe("the snippets of a file", () => {
  const some = (...more: object[]): object => ({ items: [KEYS, ...more] });

  it("are those that are for its format, or for any", async () => {
    const page = await open("/templates/rhel-kickstart", {
      "GET /snippets": some(
        snippetOf(7, "clean-up", { format: "kickstart" }),
        snippetOf(8, "windows-install", { format: "unattend" }),
      ),
    });
    await button(page, "Snippets2");
    expect(items(page)).toEqual(["ssh-authorized-keysPuts in the keys that may sign in Line 7", "clean-upInclude"]);
    expect(beside(page)).toContain("Each goes in where the cursor is.");
    await button(page, "Line 7");
    await button(page, "Include clean-up");
    expect(textOf(page)).toContain('%post\n{% include "ssh-authorized-keys" %}\n{% include "clean-up" %}\n%end\n');
    expect([at(page), items(page)[1]]).toEqual(["Line 8, column 1", "clean-up Line 8"]);
    await button(page, "clean-up");
    expect(page.app.find(".nb-item-open").exists()).toBe(true);
  });

  it("are not offered where one can’t go in just anywhere", async () => {
    const page = await open("/templates/rhel-kickstart", {
      "GET /templates/3": { ...ROCKY, format: "cloud-init" },
      "GET /formats/cloud-init": { ...KICKSTART, id: "cloud-init" },
      "POST /formats/cloud-init/read": reading(),
    });
    expect(parts(page)).toEqual(["Install mode and source1 of 2", "Accounts1 of 2"]);
  });

  it("are all there is where nothing is known of a format", async () => {
    const page = await open("/templates/rhel-kickstart", { "GET /templates/3": { ...ROCKY, format: "other" } });
    expect(beside(page)).toContain("Netboot does not know what a file like this can say");
    expect(parts(page)).toEqual(["Snippets1"]);
    expect(items(page), "and they are open").toHaveLength(1);
  });
});

describe("the checks", () => {
  const NO_REBOOT = problem("It never reboots", { more: "The installer waits for a key.", mend: "reboot" });
  const NO_DISK = problem("There is no disk", { more: "Nothing says where it goes.", line: 2, also: 4, stops: true });

  it("say what an installer would trip over, and where", async () => {
    const page = await open("/templates/rhel-kickstart", {
      [READ]: reading(NO_DISK, NO_REBOOT),
      [PLACE]: edit(2, "reboot"),
    });
    expect(marked(page, "wrong")).toEqual(["lang en_US.UTF-8", "rootpw --lock"]);
    await page.press("2 problems");
    expect(document.activeElement?.classList.contains("nb-beside"), "on a phone they are out of sight").toBe(true);
    expect(page.app.get(".nb-help .nb-count").text()).toBe("2");
    expect(items(page)).toEqual([
      "There is no diskNothing says where it goes. Line 2",
      "It never rebootsThe installer waits for a key. Add",
    ]);
    expect(page.app.findAll(".nb-found .nb-disc-bad")).toHaveLength(1);
    await button(page, "Line 2");
    expect(at(page)).toBe("Line 2, column 1");
    page.server.answers[READ] = reading();
    await button(page, "Add");
    expect(textOf(page)).toContain("text\nreboot\n");
    expect(beside(page)).toContain("No problemsAn installer never checks its answer file");
    expect(document.activeElement?.getAttribute("aria-label"), "the button is gone").toBe("Checks");
  });

  it("wait until whoever writes pauses, and are then about all that they wrote", async () => {
    const page = await open("/templates/rhel-kickstart");
    expect(times(page, READ)).toBe(1);
    await write(page, 1, "# a\n");
    vi.advanceTimersByTime(400);
    await write(page, 1, "# b\n");
    vi.advanceTimersByTime(400);
    expect(times(page, READ)).toBe(1);
    await pause();
    expect(times(page, READ)).toBe(2);
    expect(page.server.asked).toHaveBeenLastCalledWith(READ, { body: `# b\n# a\n${ROCKY.body}` });
    await write(page, 1, "# c\n");
    await page.press("Undo");
    await write(page, 1, "# b\n# a\n");
    await pause();
    expect(times(page, READ), "it knows about this one").toBe(2);
  });

  it("are never those of an earlier text", async () => {
    const page = await open("/templates/rhel-kickstart");
    const answers: ((reading: unknown) => void)[] = [];
    page.server.answers[READ] = () => new Promise((resolve) => answers.push(resolve));
    await write(page, 1, "# a\n");
    await pause();
    await write(page, 1, "# b\n");
    await pause();
    answers[1]!({ lines: {}, problems: [NO_DISK] });
    await settled();
    answers[0]!({ lines: {}, problems: [] });
    await settled();
    expect(page.app.get(".nb-file footer").text()).toContain("1 problem");
  });

  it("have only looked at the Jinja where nothing is known of a format", async () => {
    const page = await open("/templates/rhel-kickstart", { "GET /templates/3": { ...ROCKY, format: "other" } });
    await page.press("No problems");
    expect(beside(page)).toContain("It has only looked at the Jinja in it.");
  });

  it("say when nobody could look, and look again once somebody can", async () => {
    const page = await open("/templates/rhel-kickstart", { [READ]: () => new Promise(() => undefined) });
    await page.app.findAll(".nb-help .nb-segments button")[1]!.trigger("click");
    expect(beside(page)).toContain("Looking through the file");
    page.server.answers[READ] = refuse(500, "Something went wrong.");
    useConnectionStore().returns++;
    await settled();
    expect(page.app.get(".nb-help [role=alert]").text()).toBe("Something went wrong.");
    delete page.server.answers[READ];
    await write(page, 1, "# a\n");
    await pause();
    expect(page.app.get(".nb-help [role=alert]").text(), "the frame says that nobody answers").toBe(
      "Something went wrong.",
    );
    page.server.answers[READ] = reading();
    useConnectionStore().returns++;
    await settled();
    expect(beside(page)).toContain("No problems");
  });

  it("offer a viewer nothing to put right", async () => {
    const page = await open("/templates/rhel-kickstart", { ...VIEWER, [READ]: reading(NO_REBOOT) });
    await page.press("1 problem");
    expect(items(page)).toEqual(["It never rebootsThe installer waits for a key."]);
  });
});

describe("the preview", () => {
  const show = async (answer: Filled): Promise<Opened> => {
    const page = await open("/templates/rhel-kickstart", { [PREVIEW]: answer });
    expect(times(page, PREVIEW), "nobody has asked for it").toBe(0);
    await page.press("Preview");
    return page;
  };
  const changes = { body: ROCKY.body, format: "kickstart" };

  it("is what a machine would be sent, or one that is made up", async () => {
    const page = await show(filled({ text: "network --hostname=ceph01\n" }));
    expect(page.server.asked).toHaveBeenLastCalledWith(PREVIEW, { machine_id: 21, changes });
    expect(page.app.get(".nb-help .nb-code").text()).toContain("network --hostname=ceph01");
    expect(page.app.find(".nb-bench-wide").exists()).toBe(true);
    const whose = page.app.get("select");
    expect(whose.findAll("option").map((one) => one.text())).toEqual([
      "Written for an example machine",
      "Written for ceph01",
      "Written for ceph02",
    ]);
    await whose.setValue(22);
    await settled();
    expect(page.server.asked).toHaveBeenLastCalledWith(PREVIEW, { machine_id: 22, changes });
    await whose.setValue(0);
    await settled();
    expect(page.server.asked).toHaveBeenLastCalledWith(PREVIEW, { changes });
  });

  it("never stands under the name of another machine, however long that one’s takes", async () => {
    const page = await show(filled({ text: "network --hostname=ceph01\n" }));
    // What can be read of it, and whether it can be copied.
    const now = (): [string, boolean] => [
      page.app
        .findAll(".nb-help > :is(.nb-code, p, .alert)")
        .map((one) => one.text())
        .join(),
      page.app.find(".nb-help .nb-sent > button:not([disabled])").exists(),
    ];
    const pick = async (id: number): Promise<void> => {
      await page.app.get("select").setValue(id);
      await settled();
    };
    expect(now()).toEqual(["network --hostname=ceph01", true]);
    const answer = Promise.withResolvers<Response>();
    page.server.answers[PREVIEW] = () => answer.promise;
    await pick(22);
    expect(now()).toEqual(["Filling it in", false]);
    answer.resolve(refuse(404, "This machine is not here."));
    await settled();
    expect(now()).toEqual(["This machine is not here.", false]);
    page.server.answers[PREVIEW] = () => new Promise(() => undefined);
    await pick(0);
    expect(now()).toEqual(["Filling it in", false]);
  });

  it("follows what is written", async () => {
    const page = await show(filled({ text: "text\n" }));
    await write(page, 1, "# a\n");
    expect(times(page, PREVIEW)).toBe(1);
    page.server.answers[PREVIEW] = filled({ text: "# a\ntext\n" });
    await pause();
    expect(page.server.asked).toHaveBeenCalledWith(PREVIEW, {
      machine_id: 21,
      changes: { body: `# a\n${ROCKY.body}`, format: "kickstart" },
    });
    expect(page.app.get(".nb-help .nb-code").text()).toContain("# a");
  });

  it("says why there is none, and where", async () => {
    const page = await show(filled({ error: "There is no value called hostnam.", line: 4 }));
    expect(beside(page)).toContain("There is no value called hostnam. Line 4");
    await button(page, "Line 4");
    expect(at(page)).toBe("Line 4, column 1");
  });

  it("says when that is in a snippet", async () => {
    const page = await show(filled({ error: "A block is never closed.", line: 2, snippet: "ssh-authorized-keys" }));
    expect(beside(page)).toContain("That is in the snippet “ssh-authorized-keys”, on line 2.");
    expect(page.app.find(".nb-help .nb-to-line").exists()).toBe(false);
    page.server.answers[PREVIEW] = filled({ error: "They include each other.", snippet: "ssh-authorized-keys" });
    await page.app.get("select").setValue(22);
    await settled();
    expect(beside(page)).toContain("That is in the snippet “ssh-authorized-keys”.");
  });

  it("says so when it can’t be had", async () => {
    const page = await open("/templates/rhel-kickstart", { [PREVIEW]: () => new Promise(() => undefined) });
    await page.press("Preview");
    expect(beside(page)).toContain("Filling it in");
    page.server.answers[PREVIEW] = refuse(404, "This machine is not here.");
    await page.app.get("select").setValue(22);
    await settled();
    expect(page.app.get(".nb-help [role=alert]").text()).toBe("This machine is not here.");
  });

  it("is for an example machine while no machine gets it", async () => {
    const page = await open("/templates/rhel-kickstart", {
      "GET /templates/3": { ...ROCKY, written_for: [] },
      [PREVIEW]: filled({ text: "text\n" }),
    });
    await page.press("Preview");
    expect(page.server.asked).toHaveBeenLastCalledWith(PREVIEW, { changes });
  });
});

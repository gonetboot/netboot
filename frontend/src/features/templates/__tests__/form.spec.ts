// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { refuse } from "@/__tests__/server";
import {
  bar,
  button,
  choose,
  editorOf,
  KEYS,
  marked,
  openRacks,
  pause,
  PLACE,
  place,
  plain,
  problem,
  RACKS,
  READ,
  reading,
  ROCKY,
  said,
  snippetOf,
  TAKE_OUT,
  textOf,
  write,
} from "@/features/templates/__tests__/files";
import type { Edited, TemplateInFull } from "@/features/templates/api";

// A part of an answer file while somebody edits it: its fields in the place of its lines.

beforeEach(() => void vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "performance"] }));
afterEach(() => vi.useRealTimers());

const body = (...parts: string[]): Partial<TemplateInFull> => ({ body: `${parts.join("\n")}\n` });
const line = (page: Opened, begins: string): string | undefined =>
  textOf(page)
    .split("\n")
    .find((one) => one.startsWith(begins));
const rows = (page: Opened): string[] =>
  page.app.findAll(".nb-setting").map((row) => row.attributes("data-setting") ?? "off");
const row = (page: Opened, key: string) => page.app.get(`[data-setting="${key}"]`);
const wrong = (page: Opened): string[] => page.app.findAll(".nb-setting-wrong").map((one) => one.text());
const isOn = (page: Opened, label: string): boolean => page.field(label).checked;
const times = (page: Opened, request: string): number =>
  page.server.asked.mock.calls.filter(([asked]) => asked === request).length;
const focused = (): string => document.activeElement!.getAttribute("aria-label") ?? document.activeElement!.outerHTML;

async function turn(page: Opened, label: string): Promise<void> {
  page.field(label).click();
  await settled();
}
// type writes in a field and stays in it.
async function type(page: Opened, label: string, words: string): Promise<void> {
  const input = page.field(label);
  input.focus();
  input.value = words;
  input.dispatchEvent(new Event("input"));
  await settled();
}
const press = async (page: Opened, at: string, key: string, more: KeyboardEventInit = {}): Promise<void> => {
  await page.app.get(at).trigger("keydown", { key, ...more });
  await settled();
};

describe("a part that somebody edits", () => {
  it("is its fields in the place of its lines, until they are done", async () => {
    const page = await openRacks();
    await button(page, "Edit Clock");
    expect(page.app.find("[data-n='13']").exists()).toBe(false);
    expect(document.activeElement!.textContent).toBe("Clock");
    expect(rows(page)).toEqual(["timezone 1"]);
    expect(plain(page.app.get(".nb-cut-form").text())).toBe(
      "ClockDoneTime zonePer machine, elseSame for allIts clock is in UTCA machine’s own is in timezone.Done",
    );
    await turn(page, "Its clock is in UTC");
    expect(line(page, "timezone")).toBe('timezone zone=[{{ timezone | default("UTC") }}] utc=[false]');
    expect(bar(page)).toBe("You changed 1 line");
    await button(page, "Done");
    expect(page.app.find(".nb-cut-form").exists()).toBe(false);
    expect(marked(page, "changed").map(plain)).toEqual([
      'timezone zone=[{{ timezone | default("UTC") }}] utc=[false]Change: Time zone',
    ]);
    expect(focused(), "it goes on where it began").toBe("Edit Clock");
  });

  it("opens at a setting whose name somebody presses", async () => {
    const page = await openRacks();
    await button(page, "Change: Another account");
    expect(document.activeElement).toBe(page.field("Username"));
    expect(row(page, "user 1").classes()).toContain("nb-setting-found");
    vi.advanceTimersByTime(2_000);
    expect(row(page, "user 1").classes()).not.toContain("nb-setting-found");
    await button(page, "Change: No desktop");
    expect(page.app.get("details").attributes("open"), "it is one of those that are folded away").toBeDefined();
    expect(document.activeElement).toBe(page.field("No desktop"));
    expect(page.app.findAll(".nb-cut-form")).toHaveLength(2);
  });

  it("can be left by the keyboard, and when the cursor goes to one of its lines", async () => {
    const page = await openRacks();
    await button(page, "Edit Clock");
    await press(page, ".nb-cut-form h2", "Escape");
    expect(page.app.find(".nb-cut-form").exists()).toBe(false);
    await button(page, "Edit Clock");
    await page.app.get(".nb-cut-form").trigger("submit");
    await settled();
    expect(page.app.find(".nb-cut-form").exists()).toBe(false);
    await button(page, "Edit Clock");
    const view = editorOf(page);
    view.dispatch({ selection: { anchor: view.state.doc.line(13).from } });
    await settled();
    expect(page.app.find(".nb-cut-form").exists()).toBe(false);
  });

  it("comes into sight again when it was longer than the page", async () => {
    const page = await openRacks();
    await button(page, "Edit Clock");
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockReturnValue({ top: -500 } as DOMRect);
    const { state } = editorOf(page);
    const dispatch = vi.spyOn(editorOf(page), "dispatch");
    await button(page, "Done");
    const at = dispatch.mock.calls.flat().flatMap((one) => ("effects" in one ? [one.effects].flat() : []));
    expect(at.map((effect) => (effect?.value as { range?: { head: number } }).range?.head)).toContain(
      state.doc.line(12).from,
    );
  });

  it("goes once there is no such part any more", async () => {
    const page = await openRacks();
    await button(page, "Edit Clock");
    page.server.answers["GET /templates/3"] = { ...ROCKY, ...body("text"), version: "v2" };
    const view = editorOf(page);
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: "text\n" } });
    await pause();
    expect(page.app.find(".nb-cut-form").exists()).toBe(false);
  });

  it("says what its settings are for, also where there is no room for it beside them", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    const root = row(page, "rootpw 1");
    expect(root.get(".nb-setting-about").text()).toBe("The hash is in root_password_crypted.");
    await button(page, "About Root signs in");
    expect([root.classes("nb-setting-told"), page.app.get("[aria-label='About Root signs in']").attributes()]).toEqual([
      true,
      expect.objectContaining({ "aria-expanded": "true" }),
    ]);
    await button(page, "Edit Clock");
    await button(page, "About Time zone");
    expect(row(page, "timezone 1").classes("nb-setting-told")).toBe(true);
  });

  it("says when some of it only holds for some machines", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    expect(page.app.findAll(".nb-cut-where").map((one) => one.text())).toEqual(["Only with user_password_crypted"]);
    await button(page, "user_password_crypted");
    expect(page.app.get(".nb-asked h2").text()).toBe("The password of that account, as a hash");
    page.app.unmount();
    const other = await openRacks({}, body("### Accounts ###", "{% if a and b %}", "user name=[ops]", "{% endif %}"));
    await button(other, "Edit Accounts");
    expect(other.app.get(".nb-cut-where code").text(), "in its own words where nobody has others").toBe("a and b");
  });

  it("leads from what it says to what each machine has", async () => {
    const own = (machines: string[]): object => ({ value: "x", hidden: false, from: "machine", of: "", machines });
    const page = await openRacks(
      { "GET /templates/3/variables": { timezone: [own(["a", "b"])], root_password_crypted: [own(["a"])] } },
      { written_for: ["a", "b", "c"].map((name, id) => ({ id, name })) },
    );
    const asked = (): string => page.app.get(".nb-asked").attributes("aria-label")!;
    await button(page, "Edit Clock");
    await button(page, "a and b have their own");
    expect(asked()).toBe("timezone");
    await button(page, "Edit Accounts");
    await button(page, "root_password_crypted");
    expect(asked()).toBe("root_password_crypted");
  });

  it("has what was written by hand as it is, to be written in too", async () => {
    const page = await openRacks(
      {},
      body("### Clock ###", "mine one", "mine two", "timezone utc=[true]", "mine three"),
    );
    await button(page, "Edit Clock");
    const fields = page.app.findAll<HTMLTextAreaElement>(".nb-cut-mine textarea");
    expect(fields.map(({ element }) => element.value)).toEqual(["mine one\nmine two", "mine three"]);
    await fields[0]!.trigger("focus");
    await fields[0]!.setValue("mine 1\nmine 2\nmine 2b");
    await fields[0]!.setValue("mine 1\nmine 2\nmine 2c");
    await fields[0]!.trigger("blur");
    await pause();
    expect(textOf(page)).toBe("### Clock ###\nmine 1\nmine 2\nmine 2c\ntimezone utc=[true]\nmine three\n");
    await page.app.findAll(".nb-cut-mine textarea")[1]!.setValue("mine 3");
    expect(textOf(page)).toBe("### Clock ###\nmine 1\nmine 2\nmine 2c\ntimezone utc=[true]\nmine 3\n");
  });

  it("leads to where a setting is that has some of its lines here", async () => {
    const page = await openRacks(
      {},
      body(
        "### Disk ###",
        "filesystem filesystem=[xfs]",
        "### Packages ###",
        "also filesystem",
        "packages names=[vim]",
      ),
    );
    expect(page.app.findAll("[data-n='4'] .nb-cut-label").map((one) => one.text())).toEqual(["Change: File system"]);
    await button(page, "Edit Packages");
    expect(page.app.get(".nb-cut-goes").text()).toContain("Some lines here belong to “File system”, in another part.");
    await button(page, "Go there");
    expect(document.activeElement).toBe(page.field("File system"));
  });
});

describe("a field", () => {
  it("has the file say what somebody writes, as they write it", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    await type(page, "Username", "o");
    await type(page, "Username", "ops2");
    expect(page.server.asked).toHaveBeenLastCalledWith(PLACE, {
      body: RACKS.replace("name=[ops]", "name=[o]"),
      directive: "user",
      line: 18,
      values: { name: "ops2" },
    });
    expect(line(page, "user")).toBe("user name=[ops2] groups=[wheel]");
    expect(document.activeElement).toBe(page.field("Username"));
    expect(row(page, "user 1").get("small").text()).toBe("In small letters.");
    expect(times(page, READ), "what is known of the text comes along").toBe(1);
  });

  it("only sends what counts when somebody writes faster than the server answers", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    const answers: (() => void)[] = [];
    page.server.answers[PLACE] = (sent: unknown) => new Promise((resolve) => answers.push(() => resolve(place(sent))));
    for (const name of ["a", "ab", "abc"]) await type(page, "Username", name);
    expect(times(page, PLACE)).toBe(1);
    answers[0]!();
    await settled();
    expect(line(page, "user")).toBe("user name=[a] groups=[wheel]");
    expect(page.field("Username").value, "nobody’s letters are taken away").toBe("abc");
    expect(times(page, PLACE)).toBe(2);
    answers[1]!();
    await settled();
    expect(line(page, "user")).toBe("user name=[abc] groups=[wheel]");
  });

  it("asks again when the text has become another one meanwhile", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    const answers: (() => void)[] = [];
    page.server.answers[PLACE] = (sent: unknown) => new Promise((resolve) => answers.push(() => resolve(place(sent))));
    await type(page, "Username", "abc");
    await write(page, 1, "# mine\n");
    answers[0]!();
    await settled();
    expect(line(page, "user"), "that was about another text").toBe("user name=[ops] groups=[wheel]");
    expect(page.server.asked).toHaveBeenLastCalledWith(PLACE, expect.objectContaining({ line: 19 }));
    answers[1]!();
    await settled();
    expect(textOf(page)).toBe(`# mine\n${RACKS.replace("name=[ops]", "name=[abc]")}`);
  });

  it("keeps what cannot be, and says why, while the file stays as it is", async () => {
    const why = "A username has no spaces.";
    const page = await openRacks();
    await button(page, "Edit Accounts");
    page.server.answers[PLACE] = refuse(422, `name: ${why}`, { fields: { name: why } });
    await page.fill("Username", "a b");
    expect([wrong(page), page.field("Username").value]).toEqual([[why], "a b"]);
    page.server.answers[PLACE] = refuse(500, "Something went wrong.");
    await page.fill("Username", "a c");
    expect(wrong(page)).toEqual(["Something went wrong."]);
    const asked = times(page, PLACE);
    await page.fill("Username", " ");
    expect([wrong(page), times(page, PLACE)]).toEqual([["This cannot be empty."], asked]);
    expect(textOf(page)).toBe(RACKS);

    await button(page, "Done");
    expect(document.activeElement, "nobody is done with that").toBe(page.field("Username"));
    page.server.answers[PLACE] = place;
    await page.fill("Username", "ops3");
    expect(wrong(page)).toEqual([]);
    await button(page, "Done");
    expect(page.app.find(".nb-cut-form").exists()).toBe(false);
    expect(line(page, "user")).toContain("ops3");
  });

  it("says nothing of what somebody has written over by then", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    const answers: (() => void)[] = [];
    page.server.answers[PLACE] = () =>
      new Promise((resolve) => answers.push(() => resolve(refuse(422, "name: It has a blank."))));
    await type(page, "Username", "a b");
    page.server.answers[PLACE] = place;
    await type(page, "Username", "ab");
    answers[0]!();
    await settled();
    expect([wrong(page), line(page, "user")]).toEqual([[], "user name=[ab] groups=[wheel]"]);
  });

  it("can be a choice, with what the chosen one comes to", async () => {
    const page = await openRacks();
    await button(page, "Edit How it installs");
    const says = (): string[] =>
      row(page, "reboot 1")
        .findAll("small")
        .map((one) => one.text());
    expect(says()).toEqual([]);
    await choose(page, "When it finishes", "Switch off");
    expect([line(page, "reboot"), says()]).toEqual(["reboot then=[poweroff]", ["For one that is moved first."]]);
  });

  it("can be a choice that nobody else would make, which stays one to choose", async () => {
    const page = await openRacks({}, body("### How it installs ###", "reboot then=[kexec]"));
    await button(page, "Edit How it installs");
    const select = page.field("When it finishes") as unknown as HTMLSelectElement;
    expect([select.value, [...select.options].map(({ text }) => text)]).toEqual([
      "kexec",
      ["Restart", "Switch off", "kexec"],
    ]);
    page.app.unmount();
    const other = await openRacks({}, body("### How it installs ###", "reboot then=[]"));
    await button(other, "Edit How it installs");
    const empty = other.field("When it finishes") as unknown as HTMLSelectElement;
    expect([...empty.options].map(({ text }) => text)).toEqual(["Restart", "Switch off", "Nothing"]);
  });

  it("can have its own on each machine, and something for the others", async () => {
    const page = await openRacks({
      "GET /templates/3/variables": {
        timezone: [{ value: "Asia/Tokyo", hidden: false, from: "machine", of: "", machines: ["ceph01"] }],
      },
    });
    await button(page, "Edit Clock");
    expect(page.field("Time zone").value).toBe("UTC");
    expect(row(page, "timezone 1").get(".nb-setting-who").text()).toBe("ceph01 has its own");
    await page.fill("Time zone", 'a "b" \\');
    expect(line(page, "timezone")).toBe('timezone zone=[{{ timezone | default("a \\"b\\" \\\\") }}] utc=[true]');
    expect(page.field("Time zone").value).toBe('a "b" \\');
    const who = page.app.get<HTMLSelectElement>("[aria-label='Who has this: Time zone']");
    await who.setValue("all");
    await settled();
    expect(line(page, "timezone")).toBe('timezone zone=[a "b" \\] utc=[true]');
    expect(row(page, "timezone 1").find(".nb-setting-who").exists()).toBe(false);
    await who.setValue("own");
    await settled();
    expect(line(page, "timezone")).toContain("{{ timezone | default(");
  });

  it("can be each machine’s own alone", async () => {
    const of = (machines: string[]): object => ({ value: "", hidden: true, from: "machine", of: "", machines });
    const page = await openRacks({
      "GET /templates/3/variables": { root_password_crypted: [of(["ceph01"]), of(["ceph02"])] },
    });
    await button(page, "Edit Accounts");
    const root = row(page, "rootpw 1");
    expect([root.get(".nb-by p").text(), root.get(".nb-setting-who").text()]).toEqual([
      "None",
      "Each of the 2 machines has its own",
    ]);
    await page.app.get("[aria-label='Who has this: Password']").setValue("all");
    await settled();
    await page.fill("Password", "$6$x");
    expect(line(page, "rootpw")).toBe("rootpw password=[$6$x]");
  });

  it("can be some names, one more at a time", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    const names = (): string[] =>
      row(page, "user 1")
        .findAll(".nb-words > span")
        .map((one) => one.text());
    await page.fill("Its groups", "audio, video wheel audio");
    expect([line(page, "user"), names()]).toEqual([
      "user name=[ops] groups=[wheel¦audio¦video]",
      ["wheel", "audio", "video"],
    ]);
    await type(page, "Its groups", "kvm");
    await page.app.get("[aria-label='Its groups: one more']").trigger("keydown", { key: "Enter" });
    await settled();
    expect(names()).toContain("kvm");
    await type(page, "Its groups", "k");
    await page.app.get("[aria-label='Its groups: one more']").trigger("keydown", { key: "Backspace" });
    expect(names(), "there is something to take away in the field").toContain("kvm");
    await type(page, "Its groups", "");
    await page.app.get("[aria-label='Its groups: one more']").trigger("keydown", { key: "Backspace" });
    await settled();
    expect(names()).toEqual(["wheel", "audio", "video"]);
    await button(page, "Take audio out");
    expect(line(page, "user")).toBe("user name=[ops] groups=[wheel¦video]");
    await type(page, "Its groups", "disk");
    page.server.answers["PATCH /templates/3"] = (sent: unknown) => ({
      ...ROCKY,
      body: (sent as { body: string }).body,
    });
    await page.app.get("[aria-label='Its groups: one more']").trigger("keydown", { key: "s", ctrlKey: true });
    await settled();
    await settled();
    expect(page.server.asked, "whoever saves by the key means that one too").toHaveBeenLastCalledWith(
      "PATCH /templates/3",
      expect.objectContaining({ body: RACKS.replace("[wheel]", "[wheel¦video¦disk]") }),
    );
  });

  it("can be names of which one has a comma", async () => {
    const page = await openRacks({}, body("### Packages ###", "bootloader args=[quiet]"));
    await button(page, "Edit Packages");
    await page.fill("Kernel options", "console=ttyS0,115200n8 quiet");
    expect(line(page, "bootloader")).toBe("bootloader args=[quiet¦console=ttyS0,115200n8]");
  });

  it("is only asked for where another one says so, and has its unit beside it", async () => {
    const page = await openRacks(
      {},
      body("### Disk ###", "autopart separate_boot=[false] boot_size=[1024] swap=[none]"),
    );
    await button(page, "Edit Disk");
    const labels = (): string[] => page.app.findAll(".nb-setting label").map((one) => one.text());
    expect(labels()).toEqual(["Partitions", "A /boot of its own", "Swap", "File system"]);
    await turn(page, "A /boot of its own");
    expect(labels()).toEqual(["Partitions", "A /boot of its own", "Its size", "Swap", "File system"]);
    expect(page.field("Its size").parentElement!.textContent).toBe("MB");
    await page.fill("Its size", "2048");
    expect(page.app.get(".nb-cake").attributes("aria-label")).toBe(
      "The disk: Start, for the firmware; /boot, 2 GB; /, all the rest, xfs.",
    );
  });

  it("is there once where the answer of two settings is the same", async () => {
    const page = await openRacks(
      {},
      body(
        "### Disk ###",
        "filesystem filesystem=[xfs]",
        "autopart separate_boot=[false] swap=[2048] filesystem=[xfs]",
      ),
    );
    await button(page, "Edit Disk");
    expect(page.app.findAll(".nb-setting label").map((one) => one.text())).toEqual([
      "File system",
      "Partitions",
      "A /boot of its own",
      "Swap",
    ]);
  });

  it("says so where the file has it in a way that nobody could choose here", async () => {
    const page = await openRacks({}, body("### Clock ###", "timezone utc=[true]", "### Accounts ###", "rootpw odd"));
    await button(page, "Edit Clock");
    expect(plain(page.app.get(".nb-setting-says").text())).toBe("As it stands in the file Choose it here");
    await button(page, "Choose it here");
    expect(line(page, "timezone")).toBe('timezone zone=[{{ timezone | default("UTC") }}] utc=[true]');

    await button(page, "Edit Accounts");
    const lines = page.app.get<HTMLTextAreaElement>(".nb-setting-lines textarea");
    expect([lines.element.value, lines.attributes("aria-label")]).toEqual(["rootpw odd", "Root signs in"]);
    page.server.answers[PLACE] = refuse(500, "Something went wrong.");
    await button(page, "Use the fields instead");
    expect(said()).toEqual([["The file is as it was.", "Something went wrong."]]);
    page.server.answers[PLACE] = place;
    await button(page, "Use the fields instead");
    expect(line(page, "rootpw")).toBe("rootpw password=[{{ root_password_crypted }}]");
  });

  it("is not there where nothing is to be said, and still the lines can be another way", async () => {
    const odd = { lines: [{ from: 2, to: 2 }], values: null, within: null };
    const page = await openRacks(
      { [READ]: (sent: unknown) => ({ ...reading()(sent), settings: [{ id: "eula", ...odd }] }) },
      body("### How it installs ###", "eula --agreed=yes"),
    );
    await button(page, "Edit How it installs");
    const lines = page.app.get<HTMLTextAreaElement>(".nb-setting-lines textarea");
    await lines.setValue("eula --agreed");
    expect(textOf(page)).toBe("### How it installs ###\neula --agreed\n");
    await button(page, "Have it as usual");
    expect(textOf(page)).toBe("### How it installs ###\neula\n");
  });
});

describe("the snippets that run after an install", () => {
  const CLEAN = snippetOf(8, "tidy", { comment: "Tidies up. It takes a while.", format: "kickstart" });
  const more = {
    "GET /snippets": {
      items: [
        KEYS,
        CLEAN,
        snippetOf(9, "clean-up"),
        snippetOf(10, "windows-install", { for_windows: true }),
        snippetOf(11, "late", { format: "preseed" }),
      ],
    },
  };
  const post = (page: Opened): string => line(page, "post")!;

  it("are put in, in another order, and taken out, with the lines between them", async () => {
    const page = await openRacks(more);
    await button(page, "Edit After the install");
    const items = (): string[] => page.app.findAll(".nb-runs li").map((one) => plain(one.text()));
    expect(items()).toEqual(["1ssh-authorized-keysPuts in the keys that may sign in", "2"]);
    const add = page.app.get<HTMLSelectElement>("select[aria-label='Add a snippet']");
    expect(
      [...add.element.options].map(({ text }) => text),
      "not those that a setting puts in by itself",
    ).toEqual(["", "tidy"]);
    await add.setValue("tidy");
    await settled();
    expect(post(page)).toBe(
      'post scripts=[{% include "ssh-authorized-keys" %}¦systemctl enable chronyd¦{% include "tidy" %}]',
    );
    expect(items()[2]).toBe("3tidyTidies up.");
    expect(page.app.find("select[aria-label='Add a snippet']").exists(), "all of them are there").toBe(false);
    await page.app.get("textarea[aria-label='Commands of your own']").setValue("a\nb");
    await settled();
    await button(page, "Run tidy earlier");
    expect(post(page)).toBe('post scripts=[{% include "ssh-authorized-keys" %}¦{% include "tidy" %}¦a¦b]');
    await button(page, "Take these lines out");
    await button(page, "Take ssh-authorized-keys out");
    expect(post(page)).toBe('post scripts=[{% include "tidy" %}]');
  });

  it("say so when they cannot be", async () => {
    const page = await openRacks({ ...more, [PLACE]: refuse(422, "There is no such snippet.") });
    await button(page, "Edit After the install");
    await button(page, "Take these lines out");
    expect([page.app.get(".nb-runs").classes("is-invalid"), wrong(page)]).toEqual([
      true,
      ["There is no such snippet."],
    ]);
    await button(page, "Done");
    expect(page.app.get(".nb-runs").element.contains(document.activeElement), "nobody is done with that").toBe(true);
  });

  it("can be asked about, and are named also where nobody knows them", async () => {
    const page = await openRacks(
      { "GET /snippets": { items: [{ ...CLEAN, comment: "Reads `timezone`." }] } },
      body("### After the install ###", 'post scripts=[{% include "tidy" %}¦{% include "gone" %}]'),
    );
    await button(page, "Edit After the install");
    expect(page.app.findAll(".nb-runs li").map((one) => plain(one.text()))).toEqual(["1tidyReads timezone.", "2gone"]);
    await button(page, "timezone");
    expect(page.app.get(".nb-asked h2").text()).toBe("Time zone");
  });
});

describe("a setting", () => {
  it("can be said in another way", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    expect(row(page, "rootpw 1").get("small").text()).toBe("Each machine has its own.");
    page.server.answers[PLACE] = refuse(500, "Something went wrong.");
    await choose(page, "Root signs in", "Only by key");
    expect([wrong(page), (page.field("Root signs in") as unknown as HTMLSelectElement).value]).toEqual([
      ["Something went wrong."],
      "rootpw",
    ]);
    page.server.answers[PLACE] = place;
    await choose(page, "Root signs in", "Only by key");
    expect(line(page, "rootpw")).toBe("rootpw-locked");
    expect([rows(page)[0], wrong(page)]).toEqual(["rootpw 1", []]);
    expect(row(page, "rootpw 1").get("small").text()).toBe("There is no password at all.");
    expect(row(page, "rootpw 1").find(".nb-setting-out").exists(), "a file has to say one of them").toBe(false);
  });

  it("is a switch where there is nothing more to it, and stays when it is off", async () => {
    const page = await openRacks({}, body("### How it installs ###", "text", "skipx", "reboot then=[reboot]"));
    await button(page, "Edit How it installs");
    await turn(page, "No desktop");
    expect(textOf(page)).toBe("### How it installs ###\ntext\nreboot then=[reboot]\n");
    expect([rows(page), isOn(page, "No desktop")]).toEqual([["text 1", "off", "reboot 1"], false]);
    expect(
      page.app.findAll(".nb-cut-form .nb-cut-adds button").map((one) => one.text()),
      "it is there already",
    ).toEqual(["Agree to the licence"]);
    const asked = times(page, PLACE);
    await turn(page, "No desktop");
    expect(textOf(page)).toBe("### How it installs ###\ntext\nskipx\nreboot then=[reboot]\n");
    expect(times(page, PLACE), "it comes back as it was, where it was").toBe(asked);

    await turn(page, "No graphical installer");
    expect(rows(page), "the first of them stays the first").toEqual(["off", "skipx 1", "reboot 1"]);
    await turn(page, "No desktop");
    await turn(page, "No graphical installer");
    expect(times(page, PLACE), "something else has changed since").toBe(asked + 1);
    expect(textOf(page)).toBe("### How it installs ###\nreboot then=[reboot]\ntext\n");
    await button(page, "Done");
    await button(page, "Edit How it installs");
    expect(rows(page), "it was only for whoever had it open").toEqual(["reboot 1", "text 1"]);
  });

  it("says so when it cannot be turned off", async () => {
    const page = await openRacks({ [TAKE_OUT]: refuse(500, "Something went wrong.") });
    await button(page, "Edit How it installs");
    await turn(page, "No desktop");
    expect([isOn(page, "No desktop"), said()]).toEqual([true, [["The file is as it was.", "Something went wrong."]]]);
    expect(textOf(page)).toBe(RACKS);
  });

  it("stands with others like it, folded away, where there are several", async () => {
    const page = await openRacks();
    await button(page, "Edit How it installs");
    const summary = (): string => plain(page.app.get("details summary").text());
    expect(summary()).toBe("3 more, all on: no graphical installer, agree to the licence, no desktop");
    expect(page.app.findAll("details .nb-setting")).toHaveLength(3);
    await turn(page, "Agree to the licence");
    expect(summary()).toBe("3 more, 1 of them off: no graphical installer, agree to the licence, no desktop");
  });

  it("is put right also where it is folded away", async () => {
    const page = await openRacks({
      [READ]: reading(
        problem("Nobody agrees like that", {
          line: 8,
          fix: { line: 8, remove: 1, lines: ["eula", "# there"], found: 8 },
        }),
      ),
    });
    await button(page, "Change: No desktop");
    await button(page, "Put it right");
    expect(textOf(page)).toContain("eula\n# there\nskipx\n");
  });

  it("can be taken out, and put in again by whoever has no mouse", async () => {
    const page = await openRacks({}, body("### Packages ###", "packages names=[vim]", "bootloader args=[quiet]"));
    await button(page, "Edit Packages");
    await button(page, "Take Packages out");
    expect(textOf(page)).toBe("### Packages ###\nbootloader args=[quiet]\n");
    expect(document.activeElement!.textContent!.trim()).toBe("Packages");
    await button(page, "Packages", 1);
    expect(textOf(page), "with what it said").toBe("### Packages ###\npackages names=[vim]\nbootloader args=[quiet]\n");
    expect(document.activeElement).toBe(page.field("Packages"));
  });

  it("can be there several times, and one too many", async () => {
    const page = await openRacks(
      { [READ]: reading(problem("“Time zone” is set more than once", { line: 3, also: 2 })) },
      body("### Clock ###", "timezone zone=[UTC] utc=[true]", "timezone zone=[Asia/Tokyo] utc=[true]"),
    );
    await button(page, "Edit Clock");
    expect(rows(page)).toEqual(["timezone 1", "timezone 2"]);
    expect(row(page, "timezone 2").get(".nb-wrong").text()).toContain("“Time zone” is set more than once.");
    expect(row(page, "timezone 1").find(".nb-setting-out").exists()).toBe(true);
    await row(page, "timezone 2").get(".nb-setting-out").trigger("click");
    await settled();
    expect(textOf(page)).toBe("### Clock ###\ntimezone zone=[UTC] utc=[true]\n");
  });

  it("is told of when it is not there any more", async () => {
    const page = await openRacks({}, body("### Packages ###", "packages names=[vim]"));
    await button(page, "Edit Packages");
    const view = editorOf(page);
    const { from, to } = view.state.doc.line(2);
    view.dispatch({ changes: { from, to, insert: "# gone" } });
    await button(page, "Take Packages out");
    expect(said()).toEqual([["The file is as it was.", "It is not in the file any more."]]);
  });

  it("is put right where it stands", async () => {
    const wrongs = [
      problem("Tokio is no zone", {
        line: 2,
        fix: { line: 2, remove: 1, lines: ["timezone zone=[Asia/Tokyo] utc=[true]"], found: 2 },
      }),
      problem("Nobody knows this", { line: 3, fix: { line: 3, remove: 1, lines: [], found: 3 } }),
      problem("“Time zone” is in the wrong place", { line: 2, mend: "timezone" }),
      problem("“Time zone” is missing", { mend: "timezone" }),
    ];
    const page = await openRacks(
      { [READ]: reading(...wrongs) },
      body("### Clock ###", "timezone zone=[Tokio] utc=[true]", "odd"),
    );
    await button(page, "Edit Clock");
    expect(page.app.findAll(".nb-cut-form .nb-wrong").map((one) => plain(one.text()))).toEqual([
      "Nobody knows this. Put it right",
      "“Time zone” is missing. Add it",
      "Tokio is no zone. Put it right",
      "“Time zone” is in the wrong place. Put it right",
    ]);
    page.server.answers[READ] = reading(...wrongs.slice(1));
    await button(page, "Put it right", 1);
    expect(line(page, "timezone")).toBe("timezone zone=[Asia/Tokyo] utc=[true]");
    page.server.answers[READ] = reading(...wrongs.slice(2));
    await button(page, "Put it right");
    expect(textOf(page)).not.toContain("odd");
    await button(page, "Add it");
    expect(textOf(page).match(/^timezone/gm)).toHaveLength(2);
  });
});

describe("what somebody has changed in a part", () => {
  it("is put back by itself, as it was saved", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    await page.fill("Username", "carol");
    await button(page, "Edit Clock");
    expect(
      page.app.findAll(".nb-cut-form").map((one) => one.findAll("button").some((b) => b.text() === "Put it back")),
    ).toEqual([false, true]);
    await turn(page, "Its clock is in UTC");
    await button(page, "Put it back");
    expect(textOf(page), "the other part stays").toBe(RACKS.replace("[ops]", "[carol]"));
    expect(document.activeElement!.textContent, "the button is gone").toBe("Clock");
    await button(page, "Put it back");
    expect([textOf(page), bar(page)]).toEqual([RACKS, ""]);
    expect(page.field("Username").value).toBe("ops");
  });

  it("is put back also where a setting has lines elsewhere, or went altogether", async () => {
    const all = [
      "### Disk ###",
      "filesystem filesystem=[xfs]",
      "### Packages ###",
      "also filesystem",
      "packages names=[vim]",
    ];
    const page = await openRacks({}, body(...all));
    await button(page, "Edit Disk");
    await button(page, "Take File system out");
    await write(page, 3, "also not mine\n");
    expect(page.app.findAll(".nb-cut-form button").some((one) => one.text() === "Put it back")).toBe(true);
    await button(page, "Put it back");
    expect(textOf(page).split("\n")).toContain("filesystem filesystem=[xfs]");
  });

  it("is undone with all else, and what is wrong in a field with it", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    await page.fill("Username", "carol");
    await page.fill("Username", "");
    expect(wrong(page)).toHaveLength(1);
    await button(page, "Undo");
    expect([textOf(page), bar(page), wrong(page), page.field("Username").value]).toEqual([RACKS, "", [], "ops"]);
  });

  it("is not in the file any more when it was undone before the server had answered", async () => {
    const page = await openRacks();
    await button(page, "Edit Accounts");
    await page.fill("Username", "carol");
    let answer: (edited: Edited) => void = () => undefined;
    page.server.answers[PLACE] = () => new Promise((resolve) => (answer = resolve));
    await page.fill("Username", "dave");
    await type(page, "Its groups", "kvm");
    await button(page, "Undo");
    answer({ line: 18, remove: 1, lines: ["user name=[dave]"], found: 18, reading: reading()({ body: "" }) });
    await settled();
    expect([textOf(page), bar(page)]).toEqual([RACKS, ""]);
  });

  it("is waited for by whoever saves, also while it is only on its way in", async () => {
    const page = await openRacks({ "PATCH /templates/3": { ...ROCKY, body: RACKS, version: "v2" } });
    await button(page, "Edit How it installs");
    await turn(page, "No desktop");
    await write(page, 1, "# mine\n"); // which nobody has read yet, and that goes before anything is put in
    let answer: () => void = () => undefined;
    page.server.answers[READ] = (sent: unknown) => new Promise((resolve) => (answer = () => resolve(reading()(sent))));
    await turn(page, "No desktop");
    await button(page, "Save");
    expect(times(page, "PATCH /templates/3")).toBe(0);
    answer();
    await settled();
    expect(page.server.asked.mock.lastCall).toEqual([
      "PATCH /templates/3",
      { body: expect.stringContaining("skipx"), version: "v1" },
    ]);
    expect(page.server.asked.mock.lastCall![1]).toHaveProperty("body", expect.stringMatching(/^# mine\n/));
  });

  it("is waited for by whoever saves", async () => {
    const page = await openRacks({ "PATCH /templates/3": { ...ROCKY, body: RACKS, version: "v2" } });
    await write(page, 1, "# mine\n");
    await pause();
    await button(page, "Edit Accounts");
    let answer: () => void = () => undefined;
    page.server.answers[PLACE] = (sent: unknown) => new Promise((resolve) => (answer = () => resolve(place(sent))));
    await type(page, "Username", "erin");
    await button(page, "Save");
    expect(times(page, "PATCH /templates/3")).toBe(0);
    answer();
    await settled();
    expect(page.server.asked).toHaveBeenLastCalledWith("PATCH /templates/3", {
      body: `# mine\n${RACKS.replace("[ops]", "[erin]")}`,
      version: "v1",
    });
  });
});

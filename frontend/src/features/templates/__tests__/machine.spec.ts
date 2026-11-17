// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { refuse } from "@/__tests__/server";
import {
  button,
  editorOf,
  filled,
  KEYS,
  openLines,
  openRacks,
  pause,
  plain,
  RACKS,
  READ,
  textOf,
  write,
} from "@/features/templates/__tests__/files";
import type { Filled, FilledIn, Told } from "@/features/templates/api";

// What a machine is sent of an answer file, and what stands behind a name in it.

beforeEach(() => void vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
afterEach(() => vi.useRealTimers());

const PREVIEW = "POST /templates/3/preview";
const VARIABLES = "GET /templates/3/variables";
const changes = { body: RACKS, format: "kickstart" };

const SENT = `### How it installs ###
# Nobody is watching it.
text

### Clock ###
timezone zone=[Asia/Tokyo] utc=[true]

### Accounts ###
rootpw password=[$6$abc]
mkdir -p /root/.ssh
echo web01 > /etc/motd
`;
// of gives where some words of a text are, which was filled in for a name or by a snippet.
const of = (text: string, words: string, line: number, names: string[], snippet = ""): FilledIn => {
  const from = text.indexOf(words);
  return { from, to: from + words.length, line, names, snippet };
};
const WHOLE = filled({
  text: SENT,
  filled: [
    of(SENT, "Asia/Tokyo", 13, ["timezone"]),
    of(SENT, "$6$abc", 16, ["root_password_crypted", "user_password_crypted"]),
    of(SENT, "mkdir -p /root/.ssh\necho web01 > /etc/motd\n", 17, [], "ssh-authorized-keys"),
  ],
});
const told = (value: string, from: Told["from"], machines: string[], more: Partial<Told> = {}): Told => ({
  value,
  hidden: false,
  from,
  of: "",
  machines,
  ...more,
});

const times = (page: Opened, request: string): number =>
  page.server.asked.mock.calls.filter(([asked]) => asked === request).length;
const parts = (page: Opened): string[] => page.app.findAll(".nb-cut-sent").map((part) => plain(part.text()));
const got = (page: Opened): string[] => page.app.findAll(".nb-got").map((one) => one.text());
const card = (page: Opened): string[] =>
  page.app
    .get(".nb-asked")
    .findAll("h2, p, li")
    .map((one) =>
      one.element.matches("li")
        ? one
            .findAll("b, small")
            .map((words) => words.text())
            .join(": ")
        : plain(one.text()),
    );
const machine = async (page: Opened, id: number): Promise<void> => {
  await page.app.get("[aria-label='Which machine']").setValue(id);
  await settled();
};

async function show(answer: Filled = WHOLE, more: Record<string, unknown> = {}): Promise<Opened> {
  const page = await openRacks({ [PREVIEW]: answer, ...more });
  expect(times(page, PREVIEW), "nobody has asked for it").toBe(0);
  await button(page, "What a machine gets");
  return page;
}

describe("what a machine gets", () => {
  it("is the file in its parts, with what was filled in told apart", async () => {
    const page = await show();
    expect(page.server.asked).toHaveBeenCalledWith(PREVIEW, { machine_id: 21, changes });
    expect(page.server.asked, "it has parts of its own").toHaveBeenLastCalledWith(READ, { body: SENT });
    expect(parts(page), "without notes and headings").toEqual([
      "How it installstext",
      "Clocktimezone zone=[Asia/Tokyo] utc=[true]",
      "Accountsrootpw password=[$6$abc]mkdir -p /root/.sshecho web01 > /etc/motd",
    ]);
    expect(got(page).slice(0, 2)).toEqual(["Asia/Tokyo", "$6$abc"]);
    expect(
      page.app.findAll(".nb-got-snippet").map((one) => one.attributes("tabindex")),
      "it is one stop",
    ).toEqual([
      "0",
      ...Array.from({ length: page.app.findAll(".nb-got-snippet").length - 1 }, () => expect.any(String) as string),
    ]);
    expect(page.app.findAll(".nb-cut-list button").map((one) => one.text())).toEqual([
      "How it installs",
      "Clock",
      "Accounts",
    ]);
    expect(page.app.get(".nb-cut-told").text()).toContain("This is what ceph01 is sent, without the notes.");
    expect(page.app.get(".nb-cut").classes(), "the file is still there").toContain("d-none");
    await button(page, "The file");
    expect(page.app.find(".nb-cut-sent").exists()).toBe(false);
    expect(textOf(page)).toBe(RACKS);
  });

  it("goes on where somebody was reading, and leads to each part", async () => {
    const page = await openRacks({ [PREVIEW]: WHOLE });
    await button(page, "Accounts");
    const into = vi.spyOn(Element.prototype, "scrollIntoView");
    await button(page, "What a machine gets");
    await button(page, "Clock");
    expect(into.mock.contexts.map((one) => (one as HTMLElement).dataset.part)).toContain("Clock 1");
    const dispatch = vi.spyOn(editorOf(page), "dispatch");
    await button(page, "The file");
    expect(dispatch, "the editor is taken to it").toHaveBeenCalled();
    expect(page.app.get(".nb-cut-list [aria-current]").text()).toBe("Clock");
  });

  it("is that of whichever machine somebody picks, or of one that is made up", async () => {
    const page = await show();
    const whose = page.app.get("[aria-label='Which machine']");
    expect(whose.findAll("option").map((one) => one.text())).toEqual(["ceph01", "ceph02", "An example"]);
    await machine(page, 22);
    expect(page.server.asked).toHaveBeenCalledWith(PREVIEW, { machine_id: 22, changes });
    await machine(page, 0);
    expect(page.server.asked).toHaveBeenCalledWith(PREVIEW, { changes });
    expect(page.app.get(".nb-cut-told").text()).toContain("This is what a machine that is made up is sent");
    page.app.unmount();
    const other = await openRacks({ [PREVIEW]: WHOLE }, { written_for: [] });
    await button(other, "What a machine gets");
    expect(other.server.asked).toHaveBeenCalledWith(PREVIEW, { changes });
  });

  it("never stands under the name of another machine, however long that one’s takes", async () => {
    const page = await show();
    const copies = (): boolean => page.app.get(".nb-cut-tools > button").attributes("disabled") === undefined;
    const now = (): [number, string, boolean] => [
      parts(page).length,
      page.app.find(".nb-cut-told").exists() ? page.app.get(".nb-cut-told").text().slice(0, 13) : "",
      copies(),
    ];
    expect(now()).toEqual([3, "This is what ", true]);
    const answer = Promise.withResolvers<Response>();
    page.server.answers[PREVIEW] = () => answer.promise;
    await machine(page, 22);
    expect(now()).toEqual([0, "Filling it in", false]);
    answer.resolve(refuse(404, "This machine is not here."));
    await settled();
    expect([now(), page.app.get(".nb-stack [role=alert]").text()]).toEqual([
      [0, "", false],
      "This machine is not here.",
    ]);
    page.server.answers[PREVIEW] = () => new Promise(() => undefined);
    await machine(page, 0);
    expect(now()).toEqual([0, "Filling it in", false]);
  });

  it("follows what is written", async () => {
    const page = await show();
    const { state } = editorOf(page);
    editorOf(page).dispatch({ changes: { from: state.doc.line(7).from, to: state.doc.line(8).from } });
    await pause();
    expect(page.server.asked).toHaveBeenCalledWith(PREVIEW, {
      machine_id: 21,
      changes: { ...changes, body: RACKS.replace("text\n", "") },
    });
  });

  it("is not there where the file has a mistake, and says on which line", async () => {
    const page = await show(filled({ error: "There is no value called hostnam.", line: 16 }));
    expect(plain(page.app.get(".nb-stack > .alert").text())).toBe("There is no value called hostnam. Line 16");
    await button(page, "Line 16");
    expect([page.app.find(".nb-cut-sent").exists(), page.app.get(".nb-cut").classes("d-none")]).toEqual([false, false]);
    expect(document.activeElement, "at the field that is about it").toBe(page.field("Root signs in"));

    page.server.answers[PREVIEW] = filled({ error: "A block is never closed.", line: 17 });
    await button(page, "What a machine gets");
    await button(page, "Line 17");
    expect(page.app.find("[data-n='17']").exists(), "or at the line where none is").toBe(true);
  });

  it("says when that is in a snippet", async () => {
    const page = await show(filled({ error: "A block is never closed.", line: 2, snippet: "ssh-authorized-keys" }));
    const why = (): string => plain(page.app.get(".nb-stack > .alert").text());
    expect(why()).toBe("A block is never closed. That is in the snippet “ssh-authorized-keys”, on line 2.");
    page.server.answers[PREVIEW] = filled({ error: "They include each other.", snippet: "ssh-authorized-keys" });
    await machine(page, 22);
    expect(why()).toBe("They include each other. That is in the snippet “ssh-authorized-keys”.");
  });

  it("only begins what is long, until somebody wants all of it", async () => {
    const script = Array.from({ length: 14 }, (_, i) => `echo ${i}\n`).join("");
    const text = `### Accounts ###\n${script}d-i late string ${"x".repeat(500)}\ntext\n`;
    const page = await show(filled({ text, filled: [of(text, script, 3, [], "tidy")] }));
    const lines = (): number => page.app.findAll(".nb-cut-sent li").length;
    expect([lines(), page.app.findAll(".nb-cut-long").length]).toEqual([5, 1]);
    await button(page, "14 lines of tidy. Show all of them");
    expect(lines()).toBe(16);
    await button(page, "One line of 516 characters. Show all of it");
    expect(page.app.find(".nb-cut-long").exists()).toBe(false);
    await button(page, "Show less of it");
    expect(lines()).toBe(5);
  });
});

describe("a name in a file", () => {
  const TOLD = {
    timezone: [told("Asia/Tokyo", "machine", ["ceph01"])],
    locale: [told("de_DE.UTF-8", "boot_entry", ["ceph01", "ceph02"], { of: "Rocky Linux 9" })],
    root_password_crypted: [
      told("", "group", ["ceph01"], { of: "Storage", hidden: true }),
      told("", "server", ["ceph02"]),
    ],
    hostname: [told("ceph01", "netboot", ["ceph01"]), told("ceph02 ".repeat(20), "machine", ["ceph02", "x"])],
    "primary.name": [told("eno1", "netboot", ["ceph01"])],
  };
  const press = async (page: Opened, at: string): Promise<void> => {
    await page.app.get(at).trigger("click");
    await settled();
  };

  it("says what each machine has for it, and what the others get", async () => {
    const page = await openLines({ [VARIABLES]: TOLD });
    await press(page, "[data-n='13'] [data-name=timezone]");
    expect(card(page)).toEqual([
      "Time zone",
      "Comes from the machine, as timezone.",
      "Asia/Tokyo: ceph01, its own",
      "UTC: ceph02, as this file says",
    ]);
    await press(page, "[data-n='16'] [data-name=root_password_crypted]");
    expect(card(page)).toEqual([
      "Root’s password, as a hash",
      "Comes from the machine, as root_password_crypted.",
      "Only operators may read it: ceph01, from the group Storage",
      "nothing: ceph02, from the install defaults",
      "For a machine that has none: none, so only a key gets in.",
    ]);
    expect(page.app.get(".nb-asked").attributes("aria-label")).toBe("root_password_crypted");
  });

  it("says where else it can be from, and how much of it there is", async () => {
    const page = await openRacks(
      { [VARIABLES]: TOLD },
      { body: "{{ locale }} {{ hostname }}\n{{ primary.name }}\n{% if disk %}\n{{ unheard }}\n" },
    );
    await press(page, "[data-name=locale]");
    expect(card(page)).toContain("de_DE.UTF-8: ceph01 and ceph02, from Rocky Linux 9");
    await press(page, "[data-name=hostname]");
    expect(card(page).slice(2)).toEqual([
      "ceph01: ceph01, which Netboot knows",
      "ceph02 ceph02 ceph02…ph02 ceph02 ceph02: ceph02 and x, their own",
    ]);
    await press(page, "[data-name='primary.name']");
    expect(card(page).slice(2)).toEqual(["eno1: ceph01, which Netboot knows", "ceph02 has its own too."]);
    await press(page, "[data-name=disk]");
    expect(card(page)).toContain("the one it finds: ceph01 and ceph02, because nobody has said");
    expect(page.app.find("[data-name=unheard]").exists(), "nothing is known of that").toBe(false);
  });

  it("can be a snippet, which leads to its page", async () => {
    const page = await openLines();
    await press(page, "[data-snippet=ssh-authorized-keys]");
    expect(card(page)).toEqual([
      "ssh-authorized-keys",
      "Puts in the keys that may sign in.",
      "1 template includes it. Open it",
    ]);
    await press(page, ".nb-asked a");
    expect(page.at()).toBe("/snippets/ssh-authorized-keys");
  });

  it("can be a snippet that is not there, or of which nobody has said anything", async () => {
    const page = await openRacks(
      { "GET /snippets": { items: [{ ...KEYS, comment: "" }] } },
      { format: "other", body: '{% include "x" %}\n{% include "ssh-authorized-keys" %}\n' },
    );
    await press(page, "[data-snippet=x]");
    expect(card(page)).toEqual(["x", "There is no snippet of that name."]);
    await press(page, "[data-snippet=ssh-authorized-keys]");
    expect(card(page)).toEqual(["ssh-authorized-keys", "1 template includes it. Open it"]);
  });

  it("is asked about in what a machine gets, and in what is said of a setting", async () => {
    const page = await openRacks({ [PREVIEW]: WHOLE, [VARIABLES]: TOLD });
    await button(page, "What a machine gets");
    await press(page, ".nb-got:nth-of-type(2)");
    await press(page, ".nb-cut-sent:nth-of-type(3) .nb-got");
    expect(card(page)).toContain("It goes together with user_password_crypted.");
    await press(page, ".nb-asked .nb-named");
    expect(card(page)).toContain("The password of that account, as a hash");
    await page.app.get(".nb-got-snippet").trigger("keydown", { key: "Enter" });
    expect(card(page)).toContain("ssh-authorized-keys");
    await page.app.get(".nb-got").trigger("keydown", { key: " " });
    expect(card(page)).toContain("Time zone");

    await button(page, "The file");
    expect(page.app.find(".nb-asked").exists(), "it was about something else").toBe(false);
    await button(page, "root_password_crypted");
    expect(card(page)).toContain("Root’s password, as a hash");
    await page.app.get(".nb-cut-form").trigger("keydown", { key: "Escape" });
    expect(
      [page.app.find(".nb-asked").exists(), page.app.find(".nb-cut-form").exists()],
      "one after the other",
    ).toEqual([false, true]);
  });

  it("can be one that somebody made up themselves, or that nobody has", async () => {
    const page = await openRacks(
      { [VARIABLES]: { rack: [told("B7", "group", ["ceph01"], { of: "Storage" })] } },
      { body: "{{ rack }} {{ comment }}\n" },
    );
    await press(page, "[data-name=rack]");
    expect(card(page)).toEqual([
      "rack",
      "Comes from the machine, as rack.",
      "B7: ceph01, from the group Storage",
      "nothing: ceph02, because nobody has said",
    ]);
    await press(page, "[data-name=comment]");
    expect(card(page)[2]).toBe("nothing: ceph01 and ceph02, because nobody has said");
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await press(page, "[data-n='1']");
    expect(page.app.find(".nb-asked").exists(), "there is nothing to say about the words between them").toBe(false);
  });

  it("is left by doing something else", async () => {
    const page = await openLines();
    const isOpen = (): boolean => page.app.find(".nb-asked").exists();
    const ask = (): Promise<void> => press(page, "[data-name=timezone]");
    for (const away of [
      new MouseEvent("mousedown"),
      new Event("scroll"),
      new KeyboardEvent("keydown", { key: "Escape" }),
    ]) {
      await ask();
      expect(isOpen()).toBe(true);
      document.dispatchEvent(away);
      await settled();
      expect(isOpen(), away.type).toBe(false);
    }
    await ask();
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }));
    await page.app.get(".nb-asked p").trigger("mousedown");
    expect(isOpen()).toBe(true);
    await write(page, 1, "# mine\n");
    expect(isOpen(), "the file goes on being written").toBe(true);
  });

  it("is told of where there is room, under what was pressed or above it", async () => {
    const page = await openLines();
    const at = (rect: Partial<DOMRect>): void =>
      void vi
        .spyOn(Element.prototype, "getBoundingClientRect")
        .mockReturnValue({ left: 0, top: 0, bottom: 0, ...rect } as DOMRect);
    const style = (): string => page.app.get(".nb-asked").attributes("style")!;
    at({ left: 200, top: 80, bottom: 100 });
    await press(page, "[data-name=timezone]");
    expect(style()).toBe("left: 200px; width: 380px; top: 108px;");
    at({ left: 2_000, top: 700, bottom: 720 });
    await press(page, "[data-name=timezone]");
    expect(style()).toBe(`left: ${window.innerWidth - 392}px; width: 380px; bottom: ${window.innerHeight - 692}px;`);
  });
});

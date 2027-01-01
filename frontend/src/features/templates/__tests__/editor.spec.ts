// SPDX-License-Identifier: Apache-2.0

import { EditorView } from "@codemirror/view";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import {
  button,
  cursor,
  editorOf,
  marked,
  open,
  openLines,
  openRacks,
  pause,
  problem,
  RACKS,
  READ,
  reading,
  ROCKY,
  textOf,
  write,
} from "@/features/templates/__tests__/files";
import { differences, edited } from "@/features/templates/editor";
import { signedIn } from "@/__tests__/server";
import type { Format } from "@/content/formats";
import { useConnectionStore } from "@/stores/connection";
import { useStatusStore } from "@/stores/status";

beforeEach(() => void vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
afterEach(() => vi.useRealTimers());

const FILE = "GET /templates/3";
const withBody = (body: string, format: Format = "kickstart"): Record<string, unknown> => ({
  [FILE]: { ...ROCKY, body, format },
  [`GET /formats/${format}`]: { id: format, choices: [], sections: [], placed: [] },
  [`POST /formats/${format}/read`]: reading(),
});

async function press(page: Opened, key: string, more: KeyboardEventInit = {}): Promise<KeyboardEvent> {
  const event = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true, ...more });
  // CodeMirror tells keys apart by their numbers too, which an event that is made here has none of.
  Object.defineProperty(event, "keyCode", { value: { Tab: 9, Escape: 27 }[key] ?? key.toUpperCase().charCodeAt(0) });
  page.app.get(".cm-content").element.dispatchEvent(event);
  await settled();
  return event;
}
const undo = (page: Opened): Promise<KeyboardEvent> => press(page, "z", { ctrlKey: true });
const putCursor = (page: Opened, line: number): void => {
  const view = editorOf(page);
  view.dispatch({ selection: { anchor: view.state.doc.line(line).from } });
};
const painted = (page: Opened): string[] =>
  page.app.findAll(".cm-line [class*=nb-code-]").map((piece) => `${piece.classes()[0]!.slice(8)}: ${piece.text()}`);

describe("the editor", () => {
  it("says what it is, and how somebody without a mouse gets out of it", async () => {
    const page = await openLines();
    const content = page.app.get(".cm-content");
    expect(content.attributes("aria-label")).toBe("What is in the file");
    const says = (): string => document.getElementById(content.attributes("aria-describedby")!)!.textContent.trim();
    const isAtFirst = (): boolean => document.activeElement === page.app.get(".cm-content button").element;
    expect(says()).toBe("Tab indents a line. To get out, press Escape and then Tab.");
    putCursor(page, 13);
    expect((await press(page, "Tab")).defaultPrevented, "it indents").toBe(true);
    expect(textOf(page).split("\n")[12]).toMatch(/^ {2}timezone/);
    await press(page, "Escape");
    await press(page, "Tab");
    expect(isAtFirst(), "it goes on, to the first that can be pressed").toBe(true);

    await button(page, "Accounts as fields");
    const text = textOf(page);
    await press(page, "Tab");
    expect([says(), textOf(page), isAtFirst()], "beside fields it goes on at once").toEqual(["", text, true]);
  });

  it("is no place for the keyboard where all of it is fields", async () => {
    const page = await open("/templates/rhel-kickstart");
    const writable = (): string => page.app.get(".cm-content").attributes("contenteditable")!;
    expect(writable()).toBe("false");
    await button(page, "About this file as code");
    expect(writable()).toBe("true");
    await button(page, "About this file as fields");
    expect(writable()).toBe("false");
    page.server.answers[FILE] = { ...ROCKY, body: "text\n### Of my own ###\nodd\n", version: "v2" };
    useConnectionStore().returns++; // which has the page read it again
    await pause();
    expect(writable(), "nobody knows a field for some of it").toBe("true");
    page.app.unmount();
    const other = await openRacks({}, { body: "### Clock ###\ntimezone utc=[true]\n### Of my own ###\nodd\n" });
    expect(cursor(other), "that is where somebody begins to write").toEqual([4, 1]);
  });

  it("keeps the cursor in the lines that it is in, and out of what is fields", async () => {
    const page = await openRacks();
    const view = editorOf(page);
    const { doc } = view.state;
    const marks = (): number[] => [view.state.selection.main.from, view.state.selection.main.to];
    const go = (anchor: number, head = anchor): void =>
      view.dispatch({ selection: { anchor, head }, userEvent: "select" });
    await button(page, "Clock as code");
    expect(cursor(page)).toEqual([13, 1]);
    go(doc.line(17).to);
    expect(cursor(page), "as at the end of any text").toEqual([14, 1]);
    go(0, doc.length);
    expect(marks(), "all of it is all of these").toEqual([doc.line(13).from, doc.line(14).to]);
    go(doc.line(3).from);
    expect(cursor(page), "these are lines too").toEqual([3, 1]);
    go(0, doc.length);
    expect(marks()).toEqual([0, doc.line(3).to]);

    await button(page, "Accounts as code");
    go(doc.line(13).from, doc.length);
    expect(marks(), "nothing is between the two").toEqual([doc.line(13).from, doc.line(20).to]);
    await button(page, "Accounts as fields");
    await button(page, "Clock as fields");
    expect(cursor(page), "it goes where there are lines").toEqual([1, 1]);
    expect(page.app.findAll(".nb-cut-form")).toHaveLength(4);
  });

  it("has nobody press it into lines where all of it is fields", async () => {
    const page = await open("/templates/rhel-kickstart");
    editorOf(page).dispatch({ selection: { anchor: 6 }, userEvent: "select.pointer" });
    await settled();
    expect(page.app.findAll(".nb-cut-form")).toHaveLength(1);
  });

  it("writes its styles with the pass that the page was sent with", async () => {
    const pass = document.createElement("meta");
    pass.setAttribute("property", "csp-nonce");
    pass.nonce = "let-me-in";
    document.head.append(pass);
    const page = await open("/templates/rhel-kickstart");
    expect(editorOf(page).state.facet(EditorView.cspNonce)).toBe("let-me-in");
    pass.remove();
  });

  it("paints a file by its format", async () => {
    const page = await open("/templates/rhel-kickstart", withBody('# keys\nrootpw --lock "x" {{ disk }}\n'));
    expect(painted(page)).toEqual(["comment: # keys", "command: rootpw", 'quoted: "x"', "filled: {{ disk }}"]);
  });

  it.each<[Format, string, string]>([
    ["kickstart", "text", "# text"],
    ["unattend", "<Path/>", "<!-- <Path/> -->"],
    ["ignition", "{}", "{}"],
  ])("makes a comment of a line in %s as that has them", async (format, line, comment) => {
    const page = await open("/templates/rhel-kickstart", withBody(line, format));
    await press(page, "/", { ctrlKey: true });
    expect(textOf(page)).toBe(comment);
  });

  it("looks for words in it", async () => {
    const page = await open("/templates/rhel-kickstart");
    await press(page, "f", { ctrlKey: true });
    const panel = page.app.get(".cm-search");
    expect(panel.findAll("button").map((one) => one.text())).toEqual([
      "Next",
      "Previous",
      "all",
      "Replace",
      "Replace all",
      "×",
    ]);
    expect(panel.findAll("label").map((one) => one.text())).toEqual([
      "Match case",
      "Regular expression",
      "Whole words",
    ]);
  });

  it("undoes what a field has put into it in one step, and keeps what was typed before", async () => {
    const page = await openRacks();
    await write(page, 1, "# mine\n");
    const typed = textOf(page);
    await page.fill("Username", "carol");
    await page.fill("Username", "caroline"); // which is one go
    expect(textOf(page)).toContain("user name=[caroline]");
    await undo(page);
    expect(textOf(page)).toBe(typed);
    expect(cursor(page)[0], "and it is there").toBe(19);
    await undo(page);
    expect(textOf(page)).toBe(RACKS);
  });

  it("keeps what can be undone when the file becomes one of another format", async () => {
    const page = await open("/templates/rhel-kickstart", withBody("d-i x\n"));
    await write(page, 1, "# mine\n");
    await page.press("Details");
    const format = page.field("Format") as unknown as HTMLSelectElement;
    format.value = "other";
    format.dispatchEvent(new Event("change"));
    await page.press("Done");
    await undo(page);
    expect(textOf(page)).toBe("d-i x\n");
  });

  it("leaves the cursor where it was when somebody else has saved the file", async () => {
    const page = await open("/templates/rhel-kickstart", withBody("a\nb\nc\n"));
    putCursor(page, 3);
    page.server.answers[FILE] = { ...ROCKY, body: "a\nnew\nb\nc\n", version: "v2" };
    useConnectionStore().returns++; // which has the page read it again
    await settled();
    expect(textOf(page)).toBe("a\nnew\nb\nc\n");
    expect(cursor(page), "it is at the same words").toEqual([4, 1]);
  });

  it("marks what is wrong, and has the marks go along with their lines", async () => {
    const page = await open("/templates/rhel-kickstart", {
      [READ]: reading(problem("x", { line: 4 }), problem("y", { line: 99 })),
    });
    await button(page, "About this file as code");
    const wrong = (): string[] => marked(page, "wrong").map((line) => line.replace(/Change: .*/, ""));
    expect(wrong()).toEqual(["rootpw --lock"]);
    await write(page, 1, "# a\n# b\n");
    expect(wrong(), "nobody has looked again yet").toEqual(["rootpw --lock"]);
    page.server.answers[READ] = reading();
    await pause();
    expect(wrong()).toEqual([]);
  });

  it("marks nothing as changed where all of it is", async () => {
    const page = await open("/templates/rhel-kickstart", withBody(""));
    await write(page, 1, "text\n".repeat(2_001));
    expect(page.app.get(".nb-save p").text()).toBe("You changed 2,001 lines");
    expect(marked(page, "changed")).toEqual([]);
  });

  it("is only for reading once somebody may not write any more", async () => {
    const page = await open("/templates/rhel-kickstart");
    await button(page, "As code");
    expect(page.app.get(".cm-content").attributes("contenteditable")).toBe("true");
    page.server.answers["GET /auth"] = signedIn({ role: "viewer" });
    await useStatusStore().read(); // which says so, beside every page
    await settled();
    expect(page.app.get(".cm-content").attributes("contenteditable")).toBe("false");
  });
});

describe("a change from outside", () => {
  const made = (before: string, after: string): string =>
    differences(before, after).reduceRight(
      (text, { from, to, insert }) => text.slice(0, from) + insert + text.slice(to),
      before,
    );

  it.each([
    ["a\nb\nc", "a\nx\nc", [{ from: 2, to: 3, insert: "x" }]],
    ["aa", "aaa", [{ from: 2, to: 2, insert: "a" }]],
    ["aaa", "aa", [{ from: 2, to: 3, insert: "" }]],
    ["", "a", [{ from: 0, to: 0, insert: "a" }]],
    [
      "a\nb\nc\nd",
      "x\nb\nc\ny",
      [
        { from: 0, to: 1, insert: "x" },
        { from: 6, to: 7, insert: "y" },
      ],
    ],
    ["a\nb", "a\nnew\nb", [{ from: 2, to: 2, insert: "new\n" }]],
    ["a\nb", "a\nb\nnew", [{ from: 3, to: 3, insert: "\nnew" }]],
    ["a\nold\nb", "a\nb", [{ from: 2, to: 6, insert: "" }]],
    ["a\nold", "a", [{ from: 1, to: 5, insert: "" }]],
    ["a", "a", []],
  ])("is as small as it can be from %j to %j", (before, after, changes) => {
    expect(differences(before, after)).toEqual(changes);
    expect(made(before, after)).toBe(after);
  });

  it("makes the one text of the other, whatever they are", () => {
    let seed = 7;
    const next = (below: number): number => (seed = (seed * 48_271) % 2_147_483_647) % below;
    const some = (): string => Array.from({ length: next(9) }, () => ["a", "b", "", "ab"][next(4)]!).join("\n");
    for (let i = 0; i < 300; i++) {
      const [before, after] = [some(), some()];
      expect(made(before, after), JSON.stringify([before, after])).toBe(after);
    }
  });

  it("is made exactly as it was said", () => {
    expect(edited("a\nb\nc\n", { line: 2, remove: 1, lines: ["x", "y"], found: 2 })).toBe("a\nx\ny\nc\n");
    expect(edited("a", { line: 2, remove: 0, lines: ["b"], found: 2 })).toBe("a\nb");
  });
});

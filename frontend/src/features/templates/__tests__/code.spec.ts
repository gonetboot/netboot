// SPDX-License-Identifier: Apache-2.0

import { undo } from "@codemirror/commands";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import {
  button,
  cursor,
  openLines,
  openRacks,
  editorOf,
  problem,
  RACKS,
  READ,
  reading,
  textOf,
  write,
} from "@/features/templates/__tests__/files";

// A file as code, for whoever wants all of its lines and nothing between them. It is still the same text in the same editor.

beforeEach(() => {
  localStorage.clear();
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  return () => vi.useRealTimers();
});

const PIECES = ".nb-cut h2, .nb-cut-label, .nb-cut-note, .nb-cut-adds, .nb-cut-rest";
const pieces = (page: Opened): number => page.app.findAll(PIECES).length;
const lines = (page: Opened): string[] => page.app.findAll(".nb-cut .cm-line").map((line) => line.element.textContent);
const isWritingIn = (page: Opened): boolean => document.activeElement === page.app.get(".cm-content").element;
async function find(page: Opened, words: string): Promise<void> {
  const field = page.app.get<HTMLInputElement>(".nb-finder input");
  field.element.focus();
  await field.setValue(words);
  await field.trigger("keydown", { key: "Enter" });
  await settled();
}

describe("a file as code", () => {
  it("is all of its lines with nothing between them, and still the same text", async () => {
    const page = await openRacks();
    await write(page, 1, "# mine\n");
    expect(pieces(page)).toBeGreaterThan(0);
    await button(page, "As code");
    expect(pieces(page)).toBe(0);
    expect(lines(page)).toEqual(`# mine\n${RACKS}`.split("\n"));
    undo(editorOf(page));
    await settled();
    expect(textOf(page), "what was done before can be undone").toBe(RACKS);
    await write(page, 1, "%include /tmp/all-my-own\n");
    await button(page, "The file");
    expect(pieces(page)).toBeGreaterThan(0);
    expect(textOf(page)).toBe(`%include /tmp/all-my-own\n${RACKS}`);
  });

  it("leads to each part, and says which one is being read", async () => {
    const page = await openRacks();
    await button(page, "As code");
    const here = (): string[] => page.app.findAll(".nb-cut-list [aria-current]").map((one) => one.text());
    const dispatch = vi.spyOn(editorOf(page), "dispatch");
    await button(page, "Accounts");
    expect(dispatch, "the editor is taken to it").toHaveBeenCalled();
    expect(here()).toEqual(["Accounts"]);
    vi.spyOn(performance, "now").mockReturnValue(1e9);
    window.dispatchEvent(new Event("scroll"));
    await settled();
    expect(here(), "how it begins is in no part").toEqual([]);
  });

  it("has what somebody looks for or adds as a line, with the cursor in it", async () => {
    const page = await openRacks();
    await button(page, "As code");
    await find(page, "zone");
    expect([cursor(page)[0], isWritingIn(page)]).toEqual([13, true]);
    await find(page, "hostname");
    const now = `${RACKS}\n### Network ###\nhostname name=[]\n`;
    expect(textOf(page)).toBe(now);
    expect([cursor(page)[0], isWritingIn(page)]).toEqual([now.split("\n").length - 1, true]);
    expect(page.app.find(".nb-cut-form").exists()).toBe(false);
  });

  it("says what is wrong at its line, and what is missing above all of it", async () => {
    const wrong = [problem("Nobody knows that zone", { line: 13 }), problem("It has no name", { mend: "hostname" })];
    const page = await openLines({ [READ]: reading(...wrong) });
    expect(page.app.get(".nb-cut-slot-problem").text()).toContain("Change it");
    await button(page, "As code");
    expect(page.app.get(".nb-cut-slot-problem").text(), "it is there already").toBe("Nobody knows that zone.");
    expect(page.app.get(".nb-cut-head").text()).toContain("It has no name");
    await button(page, "Add it");
    expect(textOf(page)).toContain("hostname name=[]");
    expect(isWritingIn(page)).toBe(true);
  });

  it("is remembered for the file that somebody wants that way", async () => {
    const page = await openRacks();
    await button(page, "As code");
    page.app.unmount();
    const again = await openRacks();
    expect(pieces(again)).toBe(0);
    await button(again, "The file");
    again.app.unmount();
    expect(pieces(await openRacks())).toBeGreaterThan(0);
  });

  it("is there too where a browser remembers nothing", async () => {
    const refuses = (): never => {
      throw new Error("not in this window");
    };
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(refuses);
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(refuses);
    const page = await openRacks();
    await button(page, "As code");
    expect(pieces(page)).toBe(0);
  });
});

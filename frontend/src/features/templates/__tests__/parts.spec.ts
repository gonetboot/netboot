// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn } from "@/__tests__/server";
import {
  bar,
  button,
  editorOf,
  KICKSTART,
  marked,
  more,
  openRacks,
  pause,
  plain,
  problem,
  RACKS,
  READ,
  reading,
  textOf,
  write,
} from "@/features/templates/__tests__/files";
import { useConnectionStore } from "@/stores/connection";

// An answer file as somebody finds it: cut into its parts, with a plain name at each setting. What they can do with one is in
// form.spec.ts.

beforeEach(() => void vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "performance"] }));
afterEach(() => vi.useRealTimers());

const VIEWER = { "GET /auth": signedIn({ role: "viewer" }) };

const tiles = (page: Opened): string[] => page.app.findAll(".nb-cut h2").map((title) => title.text());
const list = (page: Opened): string[] => page.app.findAll(".nb-cut-list button").map((one) => plain(one.text()));
const here = (page: Opened): string => page.app.get(".nb-cut-list [aria-current]").text();
const notes = (page: Opened): string[] => page.app.findAll(".nb-cut-note").map((note) => note.text());
const labels = (page: Opened): string[] =>
  page.app
    .findAll(".cm-line:has(.nb-cut-label)")
    .map((line) => `${line.attributes("data-n")} ${line.findAll(".nb-cut-label").map((one) => one.text())}`);
const wrongs = (page: Opened): string[] => page.app.findAll(".nb-wrong").map((one) => plain(one.text()));

describe("an answer file", () => {
  it("is cut into its parts, with a plain name at the line of each setting", async () => {
    const page = await openRacks();
    expect(tiles(page)).toEqual(["About this file", "How it installs", "Clock", "Accounts", "After the install"]);
    expect(labels(page)).toEqual([
      "7 Change: No graphical installer",
      "8 Change: Agree to the licence",
      "9 Change: No desktop",
      "10 Change: When it finishes",
      "13 Change: Time zone",
      "16 Change: Root signs in",
      "18 Change: Another account",
      "22 Change: What runs then",
    ]);
    expect(page.app.findAll(".nb-cut-head .nb-square").map((one) => one.classes()[1])).toEqual([
      "nb-slate",
      "nb-slate",
      "nb-orange",
      "nb-violet",
      "nb-green",
      "nb-slate",
    ]);
    expect(textOf(page), "it is still the same text").toBe(RACKS);
  });

  it("offers what each part could say besides, and elsewhere what no part has a place for", async () => {
    const page = await openRacks();
    const adds = page.app.findAll(".nb-cut-foot .nb-cut-adds button").map((one) => one.text());
    expect(adds, "there can be several accounts").toEqual(["Another account"]);
    expect(page.app.findAll(".nb-cut-rest > div").map((one) => plain(one.text()))).toEqual([
      "NetworkHostname",
      "DiskFile systemPartitions",
      "PackagesPackagesKernel options",
    ]);
  });

  it("has a list of its parts, which leads to each, and says which one is being read", async () => {
    const page = await openRacks();
    expect(list(page), "nobody has to be taken to how it begins").toEqual([
      "How it installs",
      "Clock",
      "Accounts",
      "After the install",
      "More settings",
    ]);
    const into = vi.spyOn(Element.prototype, "scrollIntoView");
    await button(page, "Accounts");
    expect(here(page)).toBe("Accounts");
    await button(page, "More settings");
    expect(here(page)).toBe("More settings");
    expect(into.mock.contexts.map((one) => (one as HTMLElement).dataset.part)).toEqual(["+"]);

    // Whoever scrolls is told by what is at the top of the page.
    const tops: Record<string, number> = { "How it installs 1": -400, "Clock 1": 20, "Accounts 1": 300 };
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
      return { top: tops[(this as HTMLElement).dataset?.part ?? ""] ?? 900 } as DOMRect;
    });
    window.dispatchEvent(new Event("scroll"));
    await settled();
    expect(here(page), "it goes on being the one that somebody asked for, for a moment").toBe("More settings");
    vi.advanceTimersByTime(500);
    window.dispatchEvent(new Event("scroll"));
    await settled();
    expect(here(page)).toBe("Clock");
    for (const key of Object.keys(tops)) tops[key] = 500;
    window.dispatchEvent(new Event("scroll"));
    await settled();
    expect(here(page), "above all of them").toBe("How it installs");
  });

  it("has the one that is being read in the middle of the list, where that is a row", async () => {
    const page = await openRacks();
    const nav = page.app.get<HTMLElement>(".nb-cut-list").element;
    Object.defineProperties(nav, { scrollWidth: { value: 900 }, clientWidth: { value: 300 } });
    const [, , accounts] = nav.children;
    Object.defineProperties(accounts, { offsetLeft: { value: 400 }, offsetWidth: { value: 100 } });
    await button(page, "Accounts");
    expect(nav.scrollLeft).toBe(300);
  });

  it("has its notes folded, until somebody wants to read one", async () => {
    const page = await openRacks();
    expect(notes(page)).toEqual([
      "A file for the racks, meant to be read and changed.",
      "Nobody is watching it, so it asks nothing.",
    ]);
    await button(page, "Nobody is watching it, so it asks nothing.");
    expect(page.app.get("[data-n='5']").text()).toBe("# Nobody is watching it, Fold");
    expect(notes(page)).toHaveLength(1);
    await button(page, "Fold");
    expect(notes(page)).toHaveLength(2);
  });

  it("keeps a note open that somebody is reading, whatever they write meanwhile", async () => {
    const page = await openRacks();
    await button(page, "Nobody is watching it, so it asks nothing.");
    await write(page, 1, "# mine\n");
    await pause();
    expect(page.app.get("[data-n='6']").text()).toBe("# Nobody is watching it, Fold");
    expect(notes(page)).toEqual(["mine A file for the racks, meant to be read and changed."]);
  });

  it("shows every line to whoever wants that", async () => {
    const page = await openRacks();
    await more(page, "Show every line");
    expect(notes(page)).toEqual([]);
    expect(page.app.get("[data-n='4']").text()).toBe("### How it installs ###");
    expect(page.app.find(".nb-cut-label-fold").exists()).toBe(false);
    expect(tiles(page), "each part is still a tile").toHaveLength(5);
    await more(page, "Fold the notes");
    expect([notes(page).length, page.app.find("[data-n='4']").exists()]).toEqual([2, false]);
  });

  it("is only read by a viewer", async () => {
    const page = await openRacks(VIEWER);
    expect(page.app.findAll(".nb-cut-page button").map((one) => plain(one.text()))).toEqual([
      "The file",
      "As code",
      "How it installs",
      "Clock",
      "Accounts",
      "After the install",
      "A file for the racks, meant to be read and changed.",
      "Nobody is watching it, so it asks nothing.",
    ]);
    expect(labels(page)[4]).toBe("13 Time zone");
    await page.app.get("[data-n='13'] .nb-cut-label").trigger("click");
    await settled();
    expect(page.app.find(".nb-cut-form").exists()).toBe(false);
    expect(page.app.get("[role=combobox][aria-label^='Find a s']").attributes("aria-label")).toBe("Find a setting");
  });

  it("shows what belongs to a setting while the mouse is on it", async () => {
    const page = await openRacks();
    const pointed = (): string[] => page.app.findAll(".nb-cut-pointed").map((line) => line.attributes("data-n")!);
    await page.app.get("[data-n='16']").trigger("mousemove");
    expect(pointed()).toEqual(["16"]);
    await page.app.get("[data-n='17']").trigger("mousemove");
    expect(pointed()).toEqual([]);
    await page.app.get("[data-n='16']").trigger("mousemove");
    await page.app.get(".cm-content").trigger("mouseleave");
    expect(pointed()).toEqual([]);
  });
});

describe("what nobody can say anything about", () => {
  it("waits for the first look at it", async () => {
    const page = await openRacks({ [READ]: () => new Promise(() => undefined) });
    expect(page.app.get(".nb-cut-wait").text()).toBe("Reading the file");
    expect(page.app.find(".nb-editor").exists()).toBe(false);
  });

  it.each([READ, "GET /formats/kickstart"])("is still a file to be written, after no answer to %s", async (request) => {
    const page = await openRacks({ [request]: refuse(500, "Something went wrong.") });
    expect(page.app.get(".nb-cut-page > [role=alert]").text()).toBe("Something went wrong.");
    expect([page.app.find(".nb-cut-list").exists(), tiles(page), labels(page)]).toEqual([false, [], []]);
    await write(page, 1, "# mine\n");
    expect([textOf(page), bar(page)]).toEqual([`# mine\n${RACKS}`, "You changed 1 line"]);
    page.server.answers[READ] = reading();
    page.server.answers["GET /formats/kickstart"] = KICKSTART;
    useConnectionStore().returns++;
    await settled();
    expect([page.app.find(".nb-cut-page > [role=alert]").exists(), tiles(page).length]).toEqual([false, 5]);
  });

  it("is one tile where nothing is known of its format", async () => {
    const page = await openRacks({}, { format: "other" });
    expect([tiles(page), page.app.find(".nb-cut-list").exists()]).toEqual([["The file"], false]);
    expect(page.app.find(".nb-cut-rest").exists()).toBe(false);
    expect(page.app.find("[aria-label='Find or add a snippet']").exists()).toBe(true);
  });

  it("has numbers at its lines also where all of them are empty", async () => {
    const page = await openRacks({}, { body: "\n" });
    expect(
      page.app.findAll(".cm-line").map((line) => [line.attributes("data-n"), line.classes("nb-cut-edge")]),
    ).toEqual([
      ["1", false],
      ["2", false],
    ]);
  });
});

describe("what somebody writes in the file itself", () => {
  it("has the names go along at once, and the parts are cut anew once they pause", async () => {
    const page = await openRacks();
    await write(page, 13, "# mine\n### Disk ###\n");
    expect(labels(page).slice(4)).toEqual([
      "13 Change: Time zone",
      "18 Change: Root signs in",
      "20 Change: Another account",
      "24 Change: What runs then",
    ]);
    expect(tiles(page)).toHaveLength(5);
    await pause();
    expect(labels(page)[4]).toBe("15 Change: Time zone");
    expect(tiles(page)).toEqual([
      "About this file",
      "How it installs",
      "Clock",
      "Disk",
      "Accounts",
      "After the install",
    ]);
    expect(marked(page, "changed")).toEqual(["# mine"]);
    expect(page.app.findAll(".nb-cut-foot .nb-cut-adds").map((one) => plain(one.text()))).toEqual([
      "File systemPartitions",
      "Another account",
    ]);
  });

  it("is told of as it is by then, however long an answer about an earlier text takes", async () => {
    const page = await openRacks();
    const answers: (() => void)[] = [];
    page.server.answers[READ] = (sent: unknown) =>
      new Promise((resolve) => answers.push(() => resolve(reading()(sent))));
    await write(page, 13, "### Disk ###\n");
    await pause();
    await write(page, 13, "### Network ###\n");
    await pause();
    expect(answers).toHaveLength(2);
    answers[1]!();
    await settled();
    expect(tiles(page)).toHaveLength(7);
    answers[0]!();
    await settled();
    expect(tiles(page), "that was about the text before").toHaveLength(7);
  });

  it("keeps the parts that it had for as long as it cannot be read", async () => {
    const page = await openRacks();
    const amiss = problem("It ends in the middle", { line: 19, stops: true });
    page.server.answers[READ] = (sent: unknown) => ({
      ...reading(amiss)(sent),
      parts: [],
      settings: [],
      unreadable: true,
    });
    await write(page, 13, "<\n");
    await pause();
    expect(tiles(page)).toHaveLength(5);
    expect(labels(page)).toHaveLength(8);
    expect(list(page), "the mistake is counted where it is").toContain("Accounts1");
    expect(wrongs(page)).toEqual(["It ends in the middle."]);
    expect(page.app.find(".nb-wrong button").exists(), "no field is of any help").toBe(false);
    expect(bar(page)).toBe("You changed 1 line, and one thing would stop the installer");
    page.server.answers[READ] = reading();
    await write(page, 13, "# ");
    await pause();
    expect(wrongs(page)).toEqual([]);
  });

  it("is never taken away unseen by one press of a key", async () => {
    const page = await openRacks();
    const view = editorOf(page);
    // The empty line under the note at the start of the file is the first that somebody can be in.
    const { from } = view.state.doc.line(3);
    const press = (userEvent: string, change: { from: number; to: number }): void =>
      view.dispatch({ selection: { anchor: from }, changes: change, userEvent });
    press("delete.backward", { from: from - 1, to: from });
    expect(textOf(page), "the end of the note").toBe(RACKS);
    press("delete.forward", { from, to: from + 1 });
    expect(textOf(page), "the heading after it").toBe(RACKS);
    const inLine = view.state.doc.line(13).from + 3;
    press("delete.backward", { from: inLine - 1, to: inLine });
    expect(textOf(page).split("\n")[12]).toMatch(/^tiezone/);
    view.dispatch({ selection: { anchor: 0, head: from }, userEvent: "select" });
    view.dispatch({ changes: { from: 0, to: from }, userEvent: "delete.selection" });
    expect(textOf(page), "what somebody has selected they mean").toMatch(/^\n### How/);
  });

  it("opens a note that the cursor goes into, as for whoever looks for a word", async () => {
    const page = await openRacks();
    const view = editorOf(page);
    view.dispatch({ selection: { anchor: view.state.doc.line(2).from + 2 } });
    await settled();
    expect(page.app.get("[data-n='2']").text()).toBe("# and changed.");
    expect(notes(page)).toEqual(["Nobody is watching it, so it asks nothing."]);
  });

  it("makes one part of two where the line between them is taken out", async () => {
    const page = await openRacks();
    const view = editorOf(page);
    view.dispatch({ changes: { from: view.state.doc.line(11).from, to: view.state.doc.line(13).from } });
    await settled();
    expect(tiles(page)).toEqual(["About this file", "How it installs", "Accounts", "After the install"]);
    await pause();
    expect(tiles(page)).toEqual(["About this file", "How it installs", "Accounts", "After the install"]);
    expect(labels(page)[4]).toBe("11 Change: Time zone");
  });
});

describe("what is wrong with a file", () => {
  it("is said where it is, with what puts it right", async () => {
    const page = await openRacks({
      [READ]: reading(
        problem("UCT is an old name", {
          more: "It is called UTC.",
          line: 13,
          fix: { line: 13, remove: 1, lines: ["timezone zone=[UTC] utc=[true]"], found: 13 },
        }),
        problem("It is set twice", { line: 18, also: 16 }),
        problem("Nobody knows this", { line: 17 }),
      ),
    });
    expect(marked(page, "wrong")).toHaveLength(4);
    expect(wrongs(page)).toEqual([
      "UCT is an old name. It is called UTC. Put it right",
      "Nobody knows this.",
      "It is set twice. Change it",
    ]);
    expect(list(page)).toEqual(["How it installs", "Clock1", "Accounts2", "After the install", "More settings"]);
    await button(page, "Change it");
    expect(page.app.get(".nb-cut-form").attributes("aria-label")).toBe("Accounts");
    expect(document.activeElement).toBe(page.field("Username"));
    await button(page, "Put it right");
    expect(textOf(page).split("\n")[12]).toBe("timezone zone=[UTC] utc=[true]");
  });

  it("can be that something is missing, which is added where it belongs", async () => {
    const missing = [
      problem("“Root signs in” is missing", { mend: "rootpw", stops: true }),
      problem("“Hostname” is missing", { mend: "hostname", stops: true }),
      problem("It is long"),
    ];
    const body = RACKS.replace("rootpw password=[{{ root_password_crypted }}]\n", "");
    const page = await openRacks({ [READ]: reading(...missing) }, { body });
    expect(wrongs(page)).toEqual([
      "“Root signs in” is missing. Add it",
      "“Hostname” is missing. Add it",
      "It is long.",
    ]);
    expect(list(page)).toEqual(["How it installs", "Clock", "Accounts1", "After the install", "More settings2"]);
    await write(page, 1, "# mine\n");
    expect(bar(page)).toBe("You changed 1 line, and two things would stop the installer");

    await button(page, "Add it", 1);
    expect(textOf(page)).toBe(`# mine\n${body}\n### Network ###\nhostname name=[]\n`);
    expect(document.activeElement).toBe(page.field("Hostname"));
    page.server.answers[READ] = reading(missing[0]!);
    await write(page, 1, "# and mine\n");
    await pause();
    await button(page, "Add it");
    expect(textOf(page)).toContain("{% endif %}\nrootpw password=[{{ root_password_crypted }}]\n");
    expect(page.app.findAll(".nb-cut-form").map((one) => one.attributes("aria-label"))).toEqual([
      "Accounts",
      "Network",
    ]);
  });

  it("offers a viewer nothing to put right", async () => {
    const page = await openRacks({
      ...VIEWER,
      [READ]: reading(problem("It is set twice", { line: 18 }), problem("x", { mend: "user" })),
    });
    expect(wrongs(page)).toEqual(["x.", "It is set twice."]);
    expect(page.app.find(".nb-wrong button").exists()).toBe(false);
  });
});

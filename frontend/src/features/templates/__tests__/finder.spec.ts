// SPDX-License-Identifier: Apache-2.0

import { beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn } from "@/__tests__/server";
import {
  button,
  editorOf,
  KEYS,
  KICKSTART,
  openRacks,
  PLACE,
  plain,
  RACKS,
  reading,
  said,
  snippetOf,
  textOf,
  write,
} from "@/features/templates/__tests__/files";
import type { TemplateInFull } from "@/features/templates/api";

// The one field that finds whatever a file says, and puts in what it does not say yet.

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  return () => vi.useRealTimers();
});

const FIELD = ".nb-finder input";
const SNIPPETS = {
  "GET /snippets": {
    items: [KEYS, snippetOf(8, "tidy", { comment: "Tidies up. It takes a while.", format: "kickstart" })],
  },
};

const hits = (page: Opened): string[] => page.app.findAll(".nb-hits [role=option]").map((hit) => plain(hit.text()));
const chosen = (page: Opened): string => plain(page.app.get(".nb-hits [aria-selected=true] b").text());
const press = async (page: Opened, key: string): Promise<void> => {
  await page.app.get(FIELD).trigger("keydown", { key });
  await settled();
};
async function look(page: Opened, words: string): Promise<void> {
  page.app.get<HTMLInputElement>(FIELD).element.focus();
  await page.app.get(FIELD).setValue(words);
}

describe("the field that finds settings", () => {
  it("opens with all that a file like it can say, part by part", async () => {
    const page = await openRacks(SNIPPETS);
    expect(page.app.find(".nb-hits").exists()).toBe(false);
    await page.app.get(FIELD).trigger("focus");
    expect(page.app.findAll(".nb-hits > p").map((title) => title.text())).toEqual([
      "How it installs",
      "Clock",
      "Network",
      "Disk",
      "Accounts",
      "Packages",
      "After the install",
      "Snippets",
    ]);
    expect(hits(page).slice(0, 6)).toEqual([
      "No graphical installerNobody is watching it.line 7",
      "Agree to the licenceIt asks for that.line 8",
      "No desktopA server has no need of one.line 9",
      "When it finishesWithout it the installer waits.line 10",
      "Time zoneA machine’s own is in timezone.line 13",
      "HostnameWhat it is called on the network.Add",
    ]);
    expect(hits(page).slice(-2)).toEqual([
      "ssh-authorized-keysPuts in the keys that may sign inline 22",
      "tidyTidies up.Add",
    ]);
    await press(page, "Escape");
    expect(page.app.find(".nb-hits").exists()).toBe(false);
    await page.app.get(FIELD).trigger("click");
    expect(page.app.find(".nb-hits").exists()).toBe(true);
    await page.app.get(".nb-finder").trigger("focusout", { relatedTarget: document.body });
    expect(page.app.find(".nb-hits").exists()).toBe(false);
  });

  it("finds one by its name, by what is said of it, and by what the file has for it", async () => {
    const page = await openRacks();
    await look(page, "ACCOUNT");
    expect(
      hits(page).map((hit) => hit.slice(0, 15)),
      "those whose name has it come first",
    ).toEqual(["Another account", "Root signs inTh"]);
    await look(page, "sign root");
    expect(hits(page)[0]).toContain("Root signs in");
    await look(page, "wheel");
    expect(hits(page)).toEqual(["Another accountOne local account.line 18"]);
    await look(page, "bees");
    expect(page.app.get(".nb-hits").text()).toBe("Nothing here is about “bees”.");
    await press(page, "ArrowDown");
    await press(page, "Enter");
    expect(textOf(page)).toBe(RACKS);
  });

  it("goes to one that is there, by the mouse or by the keyboard", async () => {
    const page = await openRacks();
    await look(page, "account");
    await press(page, "ArrowDown");
    expect(chosen(page)).toBe("Root signs in");
    await press(page, "ArrowDown");
    expect(chosen(page), "and round").toBe("Another account");
    await press(page, "ArrowUp");
    await page.app.findAll(".nb-hits [role=option]")[0]!.trigger("mousemove");
    expect(chosen(page)).toBe("Another account");
    await press(page, "Enter");
    expect(document.activeElement).toBe(page.field("Username"));
    expect([page.app.get<HTMLInputElement>(FIELD).element.value, page.app.find(".nb-hits").exists()]).toEqual([
      "",
      false,
    ]);
    await look(page, "zone");
    await page.app.get(".nb-hits [role=option]").trigger("click");
    await settled();
    expect(document.activeElement).toBe(page.field("Time zone"));
  });

  it("puts one in that is not, and says so", async () => {
    const page = await openRacks();
    await look(page, "hostname");
    await press(page, "Enter");
    expect(textOf(page)).toBe(`${RACKS}\n### Network ###\nhostname name=[]\n`);
    expect(document.activeElement).toBe(page.field("Hostname"));
    expect(page.app.get(".nb-cut-page > [role=status]").text()).toBe("Hostname is in the file now.");
    page.server.answers[PLACE] = refuse(422, "This text can’t be read.");
    await look(page, "kernel");
    await press(page, "Enter");
    expect(said()).toEqual([["The file is as it was.", "This text can’t be read."]]);
  });

  it("does not offer what is only known where a file has it", async () => {
    const [mode, ...others] = KICKSTART.sections;
    const [text, eula, ...more] = mode!.directives;
    const old = {
      ...KICKSTART,
      sections: [{ ...mode!, directives: [text!, { ...eula!, offered: false }, ...more] }, ...others],
    };
    const page = await openRacks({ "GET /formats/kickstart": old }, { body: "### How it installs ###\ntext\n" });
    await look(page, "licence");
    expect(hits(page)).toEqual([]);
    expect(page.app.findAll(".nb-cut-form .nb-cut-adds button").map((one) => one.text())).toEqual([
      "No desktop",
      "When it finishes",
    ]);
  });

  it("only finds for a viewer, and leads to the line", async () => {
    const page = await openRacks({ ...SNIPPETS, "GET /auth": signedIn({ role: "viewer" }) });
    await look(page, "");
    expect(hits(page).filter((hit) => !/line \d+$/.test(hit))).toEqual([]);
    await look(page, "zone");
    const dispatch = vi.spyOn(editorOf(page), "dispatch");
    await press(page, "Enter");
    expect(dispatch).toHaveBeenCalledOnce();
    expect(page.app.find(".nb-hits").exists(), "nobody has to close it").toBe(false);
    expect(page.app.find(".nb-cut-form").exists()).toBe(false);
  });
});

describe("the snippets that it finds", () => {
  it("run with the others after the install, once each", async () => {
    const page = await openRacks(SNIPPETS);
    await look(page, "tidy");
    await press(page, "Enter");
    expect(textOf(page)).toContain('systemctl enable chronyd¦{% include "tidy" %}]');
    expect(document.activeElement!.getAttribute("aria-label")).toBe("Commands of your own");
    const now = textOf(page);
    await look(page, "ssh");
    await press(page, "Enter");
    expect(textOf(page), "it is there already").toBe(now);
  });

  it("have the setting put in that runs them, where a file has none", async () => {
    const page = await openRacks(SNIPPETS, { body: "### Clock ###\ntimezone utc=[true]\n" });
    await look(page, "tidy");
    await press(page, "Enter");
    expect(textOf(page)).toBe(
      '### Clock ###\ntimezone utc=[true]\n\n### After the install ###\npost scripts=[{% include "tidy" %}]\n',
    );
    page.server.answers[PLACE] = refuse(422, "There is no such snippet.");
    await look(page, "ssh");
    await press(page, "Enter");
    expect(said()).toEqual([["The file is as it was.", "There is no such snippet."]]);
  });

  it("leave alone what somebody has written by hand, and say so", async () => {
    const by = "### After the install ###\npost cp /a /b\n";
    const page = await openRacks(SNIPPETS, { body: by });
    await look(page, "tidy");
    await press(page, "Enter");
    expect(textOf(page)).toBe(by);
    expect(said()).toEqual([
      [
        "The file is as it was.",
        "What runs there is written by hand. Put the snippet in yourself, or use the fields instead.",
      ],
    ]);
    expect(page.app.get<HTMLTextAreaElement>(".nb-setting-lines textarea").element.value).toBe("post cp /a /b");
  });

  it("go by what the file says by then, and not half a second ago", async () => {
    const page = await openRacks(SNIPPETS, { body: "### After the install ###\n\n" });
    await write(page, 2, "post scripts=[mine]");
    await look(page, "tidy");
    await press(page, "Enter");
    expect(textOf(page)).toBe('### After the install ###\npost scripts=[mine¦{% include "tidy" %}]\n');
  });

  it.each([
    ["after the line that the cursor is in", "a\nb\n", 1, "a\nNEW\nb\n"],
    ["in place of an empty line", "a\n\nb\n", 2, "a\nNEW\nb\n"],
    ["at the end, where the last line end stays", "a\n", 2, "a\nNEW\n"],
    ["after a last line without an end", "a", 1, "a\nNEW"],
    ["into an empty file", "", 1, "NEW\n"],
  ])("go %s in a file that nothing else is known of", async (_, body, line, after) => {
    const page = await openRacks(SNIPPETS, { body, format: "other" } as Partial<TemplateInFull>);
    const view = editorOf(page);
    view.dispatch({ selection: { anchor: view.state.doc.line(line).from } });
    await look(page, "ssh");
    await press(page, "Enter");
    expect(textOf(page)).toBe(after.replace("NEW", '{% include "ssh-authorized-keys" %}'));
  });

  it("are not offered where one can’t go in just anywhere, and no setting has them", async () => {
    const sections = KICKSTART.sections.filter(({ id }) => id !== "scripts");
    const page = await openRacks(
      {
        ...SNIPPETS,
        "GET /formats/cloud-init": { ...KICKSTART, id: "cloud-init", sections },
        "POST /formats/cloud-init/read": reading(),
      },
      { format: "cloud-init", body: "### Clock ###\ntimezone utc=[true]\n" },
    );
    await look(page, "");
    expect(page.app.findAll(".nb-hits > p").map((title) => title.text())).not.toContain("Snippets");
  });
});

describe("a pill", () => {
  it("adds nothing to a file that says it by now, and leads to it", async () => {
    const page = await openRacks({}, { body: "### Clock ###\n\n" });
    await write(page, 2, "timezone zone=[Asia/Tokyo] utc=[true]");
    await button(page, "Time zone");
    expect(textOf(page)).toBe("### Clock ###\ntimezone zone=[Asia/Tokyo] utc=[true]\n");
    expect(page.field("Time zone").value).toBe("Asia/Tokyo");
  });

  it("puts in what no part has a place for yet", async () => {
    const page = await openRacks();
    await button(page, "Hostname");
    expect(textOf(page)).toBe(`${RACKS}\n### Network ###\nhostname name=[]\n`);
    expect(document.activeElement).toBe(page.field("Hostname"));
  });

  it("puts in what it says", async () => {
    const page = await openRacks();
    await button(page, "Another account");
    expect(textOf(page)).toContain("{% endif %}\nuser name=[admin] groups=[]\n");
    expect(page.app.findAll("[data-setting^=user]")).toHaveLength(2);
    expect((document.activeElement as HTMLInputElement).value).toBe("admin");
  });
});

// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn } from "@/__tests__/server";
import {
  bar,
  byTemplate,
  KEYS,
  more,
  open,
  pause,
  plain,
  problem,
  reading,
  said,
  snippetOf,
  textOf,
  write,
} from "@/features/templates/__tests__/files";
import type { SnippetInFull } from "@/features/templates/api";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"], now: new Date("2000-10-24T12:00:00Z") });
});
afterEach(() => vi.useRealTimers());

const FILE = "GET /snippets/6";
const READ = "POST /formats/any/read";
const LINE = '{% include "ssh-authorized-keys" %}';

const hero = (page: Opened): string => plain(page.app.get(".nb-hero").text());
const beside = (page: Opened): string => plain(page.app.get(".nb-beside").text());
const rows = (page: Opened): string[] => page.app.findAll(".nb-beside .nb-row").map((row) => plain(row.text()));

describe("a snippet", () => {
  it("is shown with who includes it, and the line that does so", async () => {
    const page = await open("/snippets/ssh-authorized-keys");
    expect(document.title).toBe("ssh-authorized-keys · Netboot");
    expect(hero(page)).toContain("Puts in the keys that may sign in. 1 template includes it.");
    expect(textOf(page)).toBe(KEYS.body);
    expect(plain(page.app.get(".nb-file footer").text())).toContain("Shell with Jinja");
    expect(beside(page)).toContain(`Who includes it1 templatedebian-preseed For DebianIn a template, write${LINE}`);
    await page.app.get(".nb-beside .nb-row").trigger("click");
    await settled();
    expect(page.at()).toBe("/templates/debian-preseed");
  });

  it("can be in all sorts of things, and leads to each of them", async () => {
    const by = (kind: string, id: number, name: string): object => ({
      ...byTemplate(id, name),
      kind,
      system: "debian",
    });
    const page = await open("/snippets/ssh-authorized-keys", {
      [FILE]: {
        ...KEYS,
        comment: "",
        included_by: [
          byTemplate(1, "debian-preseed"),
          by("snippet", 7, "motd"),
          by("boot_entry", 2, "Debian 13"),
          by("group", 4, "Web servers"),
          by("machine", 9, "ceph01"),
        ],
      },
    });
    expect(hero(page)).toContain("1 template, 1 snippet, 1 boot entry, 1 group and 1 machine include it.");
    expect(rows(page)).toEqual([
      "debian-preseed For Debian",
      "motd A snippet",
      "Debian 13 A boot entry",
      "Web servers A group",
      "ceph01 A machine",
    ]);
    expect(page.app.findAll(".nb-beside a.nb-row").map((row) => row.attributes("href"))).toEqual([
      "/templates/debian-preseed",
      "/snippets/motd",
      "/boot-entries/debian-13",
      "/groups/web-servers",
      "/machines/ceph01",
    ]);
  });

  it("may be in nothing yet", async () => {
    const page = await open("/snippets/ssh-authorized-keys", { [FILE]: { ...KEYS, included_by: [] } });
    expect(hero(page)).toContain("Nothing includes it yet.");
    expect(beside(page)).toContain("Nothing yet.");
  });

  it("is run by Windows PE itself, if it is for that", async () => {
    const page = await open("/snippets/windows-install", {
      [FILE]: { ...KEYS, name: "windows-install", format: "unattend", for_windows: true, body: "wpeinit\n" },
    });
    expect(hero(page)).toContain("Windows PE runs it once it has started.");
    expect(beside(page)).toContain("Who runs it");
    expect(beside(page)).toContain("No file has to include it.");
    await page.app.get("main .dropdown > button").trigger("click");
    expect(page.app.findAll("main .dropdown-item").map((item) => item.text())).toEqual(["Make a copy…", "Delete…"]);
  });

  it("is read as a piece of any file, and says what is wrong with it", async () => {
    const page = await open("/snippets/ssh-authorized-keys", {
      [READ]: reading(problem("A block is never closed", { line: 1 })),
    });
    expect(beside(page)).toContain("ChecksA block is never closed Line 1");
    await write(page, 1, "# a\n");
    await page.press("Line 1");
    expect(page.app.get(".nb-file-at").text()).toBe("Line 1, column 1");
    page.server.answers[READ] = reading();
    await pause();
    expect(page.server.asked).toHaveBeenLastCalledWith(READ, { body: `# a\n${KEYS.body}` });
    expect(beside(page)).not.toContain("Checks");
    expect(
      page.app.findAll(".nb-file footer button").map((one) => one.text()),
      "there is no more to read",
    ).toEqual(["Not wrapping"]);
    page.server.answers[READ] = refuse(500, "Something went wrong.");
    await write(page, 1, "# b\n");
    await pause();
    expect(page.app.get(".nb-beside [role=alert]").text()).toBe("Something went wrong.");
  });

  it("goes on in the next line where one is long, for whoever likes that, and in the next file too", async () => {
    let page = await open("/snippets/ssh-authorized-keys");
    expect(page.app.findAll(".nb-file footer > *").map((one) => plain(one.text()))).toEqual([
      "Shell with Jinja",
      "Line 1, column 1",
      "Not wrapping",
      "No problems",
      "Saved Oct 19",
    ]);
    const wraps = (): boolean => page.app.find(".cm-lineWrapping").exists();
    await page.press("Not wrapping");
    expect(wraps()).toBe(true);
    page.app.unmount();
    page = await open("/snippets/ssh-authorized-keys");
    expect(wraps()).toBe(true);
    await page.press("Wrapping");
    expect(wraps()).toBe(false);
    page.app.unmount();
    page = await open("/snippets/ssh-authorized-keys");
    expect(wraps()).toBe(false);
  });

  it("leads from its foot to what is wrong, and from there to the line", async () => {
    const page = await open("/snippets/ssh-authorized-keys", {
      [FILE]: { ...KEYS, body: "a\nb\n" },
      [READ]: reading(problem("A block is never closed", { line: 2, stops: true })),
    });
    const focused = (): string => document.activeElement!.className;
    await page.press("1 problem");
    expect(focused()).toContain("nb-beside");
    const line = page.app.get<HTMLElement>(".nb-to-line").element;
    line.dispatchEvent(new MouseEvent("click", { detail: 1 })); // by the mouse
    await settled();
    expect(page.app.get(".nb-file-at").text()).toBe("Line 2, column 1");
    expect(focused()).toContain("nb-beside");
    line.click(); // by the keyboard
    expect(focused()).toContain("cm-content");
  });

  it("is saved with what somebody has changed", async () => {
    const page = await open("/snippets/ssh-authorized-keys");
    await write(page, 1, "# mine\n");
    await page.press("Details");
    expect(page.app.get(".nb-look").text()).toContain("A piece that several files can include");
    const format = page.field("Format") as unknown as HTMLSelectElement;
    format.value = "kickstart";
    format.dispatchEvent(new Event("change"));
    await settled();
    await page.press("Done");
    expect(bar(page)).toBe("You changed 1 line and its format");
    const saved: SnippetInFull = { ...KEYS, format: "kickstart", body: textOf(page), version: "v2" };
    page.server.answers["PATCH /snippets/6"] = saved;
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /snippets/6", {
      format: "kickstart",
      body: saved.body,
      version: "v1",
    });
    expect(bar(page)).toBe("");
  });

  it("has a line to copy, which goes into a file", async () => {
    const writeText = vi.fn(() => Promise.resolve());
    Object.assign(navigator, { clipboard: { writeText } });
    const page = await open("/snippets/ssh-authorized-keys");
    await more(page, "Copy the line that includes it");
    expect(writeText).toHaveBeenCalledWith(LINE);
    expect(said()).toEqual([["The line is copied.", LINE]]);
  });

  it("says so when its line can’t be copied", async () => {
    Object.assign(navigator, { clipboard: undefined });
    const page = await open("/snippets/ssh-authorized-keys");
    await more(page, "Copy the line that includes it");
    expect(said()).toEqual([["This browser would not copy it.", "Select it, and copy it by hand."]]);
  });

  it("can’t go while something includes it", async () => {
    const page = await open("/snippets/ssh-authorized-keys");
    await more(page, "Delete…");
    expect(plain(page.app.get("dialog").text())).toContain(
      "ssh-authorized-keys can’t be deleted yet1 template includes it. Take that line out first.",
    );
    expect(page.app.findAll("dialog .nb-row").map((row) => plain(row.text()))).toEqual(["debian-preseed For Debian"]);
  });

  it("is asked for by several", async () => {
    const page = await open("/snippets/ssh-authorized-keys", {
      [FILE]: {
        ...KEYS,
        included_by: [byTemplate(1, "debian-preseed"), { ...byTemplate(2, "mine"), format: "kickstart", system: "" }],
      },
    });
    await more(page, "Delete…");
    expect(plain(page.app.get("dialog").text())).toContain("2 templates include it. Take that line out first.");
    expect(page.app.findAll("dialog .nb-sheet").map((sheet) => sheet.classes()[1])).toEqual([
      "nb-of-debian",
      "nb-of-rhel",
    ]);
  });

  it("is needed by every Windows that is installed with it", async () => {
    const page = await open("/snippets/ssh-authorized-keys", {
      [FILE]: {
        ...KEYS,
        for_windows: true,
        included_by: [{ ...byTemplate(7, "Windows Server 2025"), kind: "boot_entry", system: "windows" }],
      },
    });
    await more(page, "Delete…");
    expect(plain(page.app.get("dialog").text())).toContain(
      "Windows PE runs it once it has started, for each of these. Take their answer file away first.",
    );
    await page.press("Close");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("goes back to the other snippets once it is deleted, or copied", async () => {
    const page = await open("/snippets/ssh-authorized-keys", {
      [FILE]: { ...KEYS, included_by: [] },
      "DELETE /snippets/6": undefined,
      "POST /snippets": snippetOf(9, "copy"),
      "GET /snippets/9": snippetOf(9, "copy"),
    });
    await more(page, "Make a copy…");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.at()).toBe("/snippets/copy");
    await page.router.push("/snippets/ssh-authorized-keys");
    await settled();
    await more(page, "Delete…");
    await page.app.get("dialog .btn-danger").trigger("click");
    await settled();
    expect([page.at(), said().at(-1)]).toEqual(["/templates?show=snippets", ["ssh-authorized-keys is deleted."]]);
  });

  it("is only read by a viewer", async () => {
    const page = await open("/snippets/ssh-authorized-keys", { "GET /auth": signedIn({ role: "viewer" }) });
    expect(page.app.find(".nb-hero button").exists()).toBe(false);
    expect(page.app.get(".cm-content").attributes("contenteditable")).toBe("false");
  });
});

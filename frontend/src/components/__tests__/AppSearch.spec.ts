// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { machineOf } from "@/__tests__/fleet";
import { refuse, signedIn, type Answer } from "@/__tests__/server";

const none = { count: 0, items: [] };
const NOTHING = { machines: none, groups: none, networks: none, boot_entries: none, templates: none, snippets: none };
const web = (n: number): object => ({
  ...machineOf(`web0${n}`, "installed", { id: n }),
  mac: "",
  address: `10.20.0.2${n}`,
});
const WEB = {
  ...NOTHING,
  machines: { count: 6, items: [1, 2, 3, 4, 5].map(web) },
  groups: { count: 1, items: [{ id: 4, name: "Web servers", count: 6, machines: [machineOf("web01")] }] },
};

beforeEach(() => void vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
afterEach(() => void vi.useRealTimers());

const open = (address = "/networks", answers: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(address, {
    "GET /auth": signedIn(),
    "GET /networks": { items: [] },
    "GET /groups": { items: [] },
    "GET /search?q=web": WEB,
    "GET /search?q=wbe01": NOTHING,
    ...answers,
  });

const field = (page: Opened): HTMLInputElement => page.app.get<HTMLInputElement>("[role=combobox]").element;
const pause = async (): Promise<void> => {
  await vi.advanceTimersByTimeAsync(120);
  await settled();
};
function type(page: Opened, words: string): void {
  field(page).focus();
  field(page).value = words;
  field(page).dispatchEvent(new Event("input"));
}
async function write(page: Opened, words: string): Promise<void> {
  type(page, words);
  await pause();
}
async function key(name: string, more: KeyboardEventInit = {}): Promise<KeyboardEvent> {
  const event = new KeyboardEvent("keydown", { key: name, bubbles: true, cancelable: true, ...more });
  (document.activeElement ?? document.body).dispatchEvent(event);
  await settled();
  return event;
}
const found = (page: Opened): string[] => page.app.findAll("[role=option]").map((one) => one.text());
const marked = (page: Opened): string | undefined => page.app.findAll("[role=option][aria-selected=true]")[0]?.text();
const asked = (page: Opened): string[] =>
  page.server.asked.mock.calls.map(([request]) => request).filter((request) => request.startsWith("GET /search"));

describe("the search", () => {
  it("answers as somebody writes, and asks once for what is written in one go", async () => {
    const page = await open();
    type(page, "w");
    type(page, "we");
    type(page, " web ");
    expect(found(page)).toEqual([]);
    await pause();
    expect(asked(page)).toEqual(["GET /search?q=web"]);
    expect(page.app.findAll(".nb-answer-of").map((one) => one.text())).toEqual(["Machines", "Groups"]);
    expect(found(page)).toEqual([
      ...[1, 2, 3, 4, 5].map((n) => `web0${n}Debian 13, 10.20.0.2${n}`),
      "and 1 more",
      "Web servers6 machines",
    ]);
    expect(page.app.findAll("mark").map((one) => one.text())).toEqual(["web", "web", "web", "web", "web", "Web"]);
    expect(page.app.get("[role=search] [role=status]").text()).toBe("7 found");
    expect(field(page).getAttribute("aria-expanded")).toBe("true");
    expect(document.getElementById(field(page).getAttribute("aria-controls")!)!.getAttribute("role")).toBe("listbox");
  });

  it("shows everything as it is shown elsewhere", async () => {
    const page = await open("/networks", {
      "GET /search?q=se": {
        machines: { count: 1, items: [{ ...machineOf("sensor1", "nothing", { system: "" }), mac: "", address: "" }] },
        groups: { count: 1, items: [{ id: 1, name: "Servers", count: 0, machines: [] }] },
        networks: { count: 1, items: [{ id: 1, name: "Servers", subnet: "10.20.0.0/24" }] },
        boot_entries: { count: 1, items: [{ id: 1, name: "Windows Server 2025", icon: "windows", method: "wimboot" }] },
        templates: { count: 1, items: [{ id: 1, name: "windows-server", format: "unattend", system: "windows" }] },
        snippets: { count: 1, items: [{ id: 1, name: "serial-console", format: "any" }] },
      },
    });
    await write(page, "se");
    expect(page.app.findAll("[role=option]").map((one) => one.element.firstElementChild!.className)).toEqual([
      "nb-ico nb-ico-none nb-ico-sm",
      "nb-folder nb-folder-xs nb-folder-empty",
      "nb-ico nb-teal nb-ico-sm",
      "nb-ico nb-of-windows nb-ico-sm",
      "nb-sheet nb-of-windows nb-sheet-sm",
      "nb-ico nb-ico-plain nb-ico-sm",
      "nb-ico nb-teal nb-ico-sm",
      "nb-ico nb-violet nb-ico-sm",
    ]);
    expect(found(page)[0], "how it does is only read out").toBe("sensor1Nothing to boot yet, Nothing yet");
  });

  it("goes through what it found with the arrows, and there with Enter", async () => {
    const page = await open();
    await write(page, "web");
    expect(marked(page)).toContain("web01");
    await key("ArrowDown");
    expect(marked(page)).toContain("web02");
    const now = document.getElementById(field(page).getAttribute("aria-activedescendant")!)!;
    expect(now.textContent).toContain("web02");
    await key("ArrowUp");
    await key("ArrowUp");
    expect(marked(page), "round the end").toContain("Web servers");
    await key("a");
    await key("Enter", { isComposing: true });
    expect(marked(page), "whatever else is pressed").toContain("Web servers");
    await key("Enter");
    expect(page.at()).toBe("/groups/web-servers");
  });

  it("goes to the first as soon as there is an answer, when Enter was quicker", async () => {
    const page = await open();
    type(page, "web");
    await key("Enter");
    expect(page.at()).toBe("/machines/web01");
    expect(asked(page)).toEqual(["GET /search?q=web"]);
  });

  it("goes nowhere when something else is written after Enter, or nothing was found", async () => {
    let answer: (found: object) => void = () => undefined;
    const page = await open("/networks", { "GET /search?q=web": () => new Promise((resolve) => (answer = resolve)) });
    type(page, "web");
    await key("Enter");
    type(page, "wbe01");
    answer(WEB);
    await pause();
    expect(page.at()).toBe("/networks");
    await key("Enter");
    expect(page.at()).toBe("/networks");
    expect(page.app.get(".nb-answer").text()).toBe(
      "Nothing is called “wbe01”A machine is found by its name, its MAC or its address.",
    );
    expect(page.app.get("[role=search] [role=status]").text()).toBe("Nothing is called “wbe01”");
    expect(field(page).getAttribute("aria-expanded")).toBe("false");
    await key("ArrowDown");
    expect(marked(page)).toBeUndefined();
  });

  it("closes with Escape, opens again with an arrow, and is empty after the next one", async () => {
    const page = await open();
    await write(page, "web");
    await key("Escape");
    expect(found(page)).toEqual([]);
    expect(field(page).value).toBe("web");
    for (const arrow of ["ArrowDown", "ArrowUp"]) {
      await key(arrow);
      expect(marked(page)).toContain("web01");
      await key("Escape");
    }
    await page.app.get("[role=combobox]").trigger("click");
    expect(marked(page)).toContain("web01");
    await key("Escape");
    await key("Escape");
    expect(field(page).value).toBe("");
    await write(page, "w".repeat(0));
    expect(asked(page), "nothing is asked for nothing").toEqual(["GET /search?q=web"]);
  });

  it("closes when somebody goes on to something else, and is there again when they are back", async () => {
    const page = await open();
    await write(page, "web");
    page.app.get<HTMLElement>("[aria-label=Clear]").element.focus();
    await settled();
    expect(found(page), "still in it").toHaveLength(7);
    page.app.get<HTMLElement>("main button.btn").element.focus();
    await settled();
    expect(found(page)).toEqual([]);
    field(page).focus();
    await settled();
    expect(found(page)).toHaveLength(7);
    await page.app.get("[aria-label=Clear]").trigger("click");
    expect(field(page).value).toBe("");
    expect(found(page)).toEqual([]);
  });

  it("leads to what is pressed, and stays when that is opened in another tab", async () => {
    const page = await open("/groups");
    await write(page, "web");
    const group = page.app.findAll("[role=option]").at(-1)!;
    await group.trigger("pointermove");
    expect(marked(page)).toContain("Web servers");
    await group.trigger("click", { metaKey: true });
    expect([page.at(), found(page).length]).toEqual(["/groups", 7]);
    await page.app.findAll("[role=option]")[5]!.trigger("click");
    await settled();
    expect(page.at()).toBe("/machines");
  });

  it("is empty again when what is pressed is the page that one is at", async () => {
    const page = await open("/groups", { "GET /search?q=groups": { ...NOTHING, groups: { count: 1, items: [] } } });
    await write(page, "groups");
    await page.app.get("[role=option]").trigger("click");
    await settled();
    expect([page.at(), field(page).value]).toEqual(["/groups", ""]);
  });

  it("says why there is no answer", async () => {
    const page = await open("/networks", { "GET /search?q=web": refuse(500, "The database doesn’t answer.") });
    await write(page, "web");
    expect(page.app.get(".nb-answer [role=alert]").text()).toBe(
      "That could not be looked forThe database doesn’t answer.",
    );
    expect(page.app.get("[role=search] [role=status]").text()).toBe("");
  });

  it("finds only the settings that somebody can go to", async () => {
    const page = await open("/networks", { "GET /auth": signedIn({ role: "viewer" }), "GET /search?q=se": NOTHING });
    await write(page, "se");
    expect(found(page)).toEqual(["SessionsSettings"]);
  });
});

describe("the / key", () => {
  it("goes to the search", async () => {
    const page = await open();
    expect((await key("/")).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(field(page));
    expect((await key("/")).defaultPrevented, "it can be written there").toBe(false);
  });

  it("is a slash where somebody writes, and nothing while a window is open", async () => {
    const page = await open();
    await key("/", { ctrlKey: true });
    expect(document.activeElement).not.toBe(field(page));
    await page.press("Add network");
    page.app.get<HTMLElement>("dialog button").element.focus();
    expect((await key("/")).defaultPrevented).toBe(false);
  });

  it("does nothing where there is no search any more", async () => {
    const page = await open("/networks", { "GET /sessions": { items: [] } });
    await page.router.push("/settings/account");
    await settled();
    expect(page.app.find("[role=search]").exists()).toBe(false);
    expect((await key("/")).defaultPrevented).toBe(false);
  });
});

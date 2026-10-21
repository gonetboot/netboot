// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { signedIn, type Answer } from "@/__tests__/server";
import type { Line, Log } from "@/features/server-settings/api";

// The clock stands still but for the timers, which a test moves on.
beforeEach(() => {
  vi.useFakeTimers({
    now: new Date(2000, 11, 23, 14, 32),
    toFake: ["Date", "setTimeout", "clearTimeout", "setInterval", "clearInterval"],
  });
});
afterEach(() => vi.useRealTimers());

const line = (id: number, level: Line["level"], message: string, details = "", day = 23): Line => ({
  id,
  at: new Date(2000, 11, day, 14, 31, 47).toISOString(),
  level,
  message,
  details,
});
const BOOTED = line(4, "info", "a machine asked to boot", "machine=web-01");
const FAILED = line(3, "error", "an import failed", 'error="connection reset by peer"');
const WARNED = line(2, "warn", "an address is in use", "ip=10.20.0.158", 22);
const LOG: Log = { items: [BOOTED, FAILED, WARNED, line(1, "debug", "starting")], bad: 2 };

const open = (address = "/settings/logs", more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(address, { "GET /auth": signedIn(), "GET /logs": LOG, ...more });
const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
const lines = (page: Opened): string[] =>
  page.app.findAll(".nb-log li").map((one) =>
    plain(
      one
        .findAll("time, b, code")
        .map((part) => part.text())
        .join(" "),
    ),
  );
const asked = (page: Opened): number =>
  page.server.asked.mock.calls.filter(([one]) => one.startsWith("GET /logs")).length;
const later = async (ms: number): Promise<void> => {
  vi.advanceTimersByTime(ms);
  await settled();
};

describe("the log", () => {
  it("says what the server has said, how bad that was and when, the newest first", async () => {
    const page = await open();
    expect(lines(page)).toEqual([
      "2:31:47 PM A machine asked to boot machine=web-01",
      '2:31:47 PM Error: An import failed error="connection reset by peer"',
      "Dec 22, 2:31:47 PM Warning: An address is in use ip=10.20.0.158",
      "2:31:47 PM Starting",
    ]);
    expect(page.app.findAll(".nb-pills a").map((one) => one.text())).toEqual([
      "Everything",
      "Machines that boot",
      "2Warnings and errors",
    ]);
  });

  it("shows only what is bad, at an address of its own", async () => {
    const page = await open("/settings/logs", { "GET /logs?level=warn": { items: [FAILED, WARNED], bad: 2 } });
    await page.app.findAll(".nb-pills a")[2]!.trigger("click");
    await settled();
    expect(page.at()).toBe("/settings/logs?level=warn");
    expect(page.app.get("[aria-current=true]").text()).toBe("2Warnings and errors");
    expect(lines(page)).toHaveLength(2);
    page.router.back();
    await settled();
    expect(lines(page)).toHaveLength(4);
  });

  it("shows only what machines do while they boot, which no web request is", async () => {
    const page = await open("/settings/logs?search=web", {
      "GET /logs?search=web": LOG,
      "GET /logs?boots=true&search=web": { items: [BOOTED], bad: 2 },
    });
    expect(page.app.findAll("[role=switch]")).toHaveLength(2);
    await page.app.findAll(".nb-pills a")[1]!.trigger("click");
    await settled();
    expect(page.at()).toBe("/settings/logs?boots=true&search=web");
    expect(page.app.get("[aria-current=true]").text()).toBe("Machines that boot");
    expect(lines(page)).toEqual(["2:31:47 PM A machine asked to boot machine=web-01"]);
    expect(page.app.findAll("[role=switch]")).toHaveLength(1);
  });

  it("is looked through for what somebody writes, once they pause", async () => {
    const page = await open("/settings/logs?search=web", {
      "GET /logs?search=web": { items: [BOOTED], bad: 0 },
      "GET /logs?search=web+01": { items: [], bad: 0 },
      "GET /logs?search=10.20": { items: [WARNED], bad: 1 },
    });
    const find = page.app.get<HTMLInputElement>("input[type=search]");
    expect(find.element.value).toBe("web");
    await find.setValue("web 0");
    await later(100);
    await find.setValue(" web 01 ");
    await later(200);
    expect(asked(page), "nobody has paused yet").toBe(1);
    await later(50);
    expect(page.at()).toBe("/settings/logs?search=web+01");
    expect(page.app.get(".nb-nothing h2").text()).toBe("Nothing it has said lately matches");
    expect(find.element.value, "what is written stays as it is").toBe(" web 01 ");
    await find.setValue("10.20");
    await find.trigger("keydown", { key: "Enter" });
    await settled();
    expect(lines(page)).toHaveLength(1);
    await page.router.push("/settings/logs");
    await settled();
    expect(find.element.value).toBe("");
  });

  it("has web requests in it when somebody wants them", async () => {
    const request = line(5, "info", "request", "path=/");
    const page = await open("/settings/logs", { "GET /logs?requests=true": { items: [request, BOOTED], bad: 0 } });
    await page.app.get("[role=switch]").setValue(true);
    await settled();
    expect(lines(page)[0]).toBe("2:31:47 PM Request path=/");
    await page.app.get("[role=switch]").setValue(false);
    await settled();
    expect([page.at(), lines(page).length]).toEqual(["/settings/logs", 4]);
  });

  it.each([
    ["/settings/logs", "GET /logs", "It has said nothing yet"],
    ["/settings/logs?level=warn", "GET /logs?level=warn", "No warnings and no errors"],
    ["/settings/logs?boots=true", "GET /logs?boots=true", "No machine has booted lately"],
  ])("says so when there is nothing at %s", async (address, request, words) => {
    const page = await open(address, { [request]: { items: [], bad: 0 } });
    expect(page.app.get(".nb-nothing h2").text()).toBe(words);
  });
});

describe("keeping up", () => {
  function see(visible: boolean): Promise<void> {
    vi.spyOn(document, "hidden", "get").mockReturnValue(!visible);
    document.dispatchEvent(new Event("visibilitychange"));
    return settled();
  }

  it("reads the log again every few seconds, until somebody wants to read it in peace", async () => {
    const page = await open();
    page.server.answers["GET /logs"] = { items: [line(5, "info", "one more"), ...LOG.items], bad: 2 };
    await later(2900);
    expect(asked(page)).toBe(1);
    await later(100);
    expect(lines(page)).toHaveLength(5);
    await later(3000);
    expect(asked(page)).toBe(3);
    const keepUp = page.app.findAll("[role=switch]")[1]!;
    await keepUp.setValue(false);
    await later(9000);
    expect(asked(page)).toBe(3);
    await keepUp.setValue(true);
    await settled();
    expect(asked(page), "it does so at once when it is wanted again").toBe(4);
  });

  it("rests while nobody can see the page", async () => {
    const page = await open();
    await see(false);
    await later(9000);
    expect(asked(page)).toBe(1);
    await see(true);
    expect(asked(page)).toBe(2);
    await page.router.push("/settings/account");
    await later(9000);
    expect(asked(page), "and is over once somebody goes to another page").toBe(2);
  });
});

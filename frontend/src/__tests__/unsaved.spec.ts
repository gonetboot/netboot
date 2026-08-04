// SPDX-License-Identifier: Apache-2.0

import { afterEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { ALICE, NOBODY, refuse, signedIn, STATUS, type Answer } from "@/__tests__/server";
import { call } from "@/api/http";
import type { General } from "@/features/server-settings/api";
import type { Me } from "@/stores/session";

const GENERAL: General = {
  settings: { public_url: "", trusted_proxies: "", log_level: "info" },
  fixed: {},
  proxy: null,
  metrics: { token: false, fixed: "", made_at: null },
  server: {
    version: "0.1.0",
    started_at: "2000-12-23T09:00:00Z",
    address: ":8080",
    engine: "SQLite",
    database: "netboot.db",
    files: "/data",
    images: "/data/iso",
  },
  disk: null,
};
const ADDRESS = "Address machines are told";
const TOLD = "http://10.20.0.5:8080";

// changed is a page with something on it that is not saved.
async function changed(more: Record<string, Answer> = {}, me: Partial<Me> = {}): Promise<Opened> {
  const page = await openApp("/settings/general", {
    "GET /health": { status: "ok", version: "1.2.3" },
    "GET /auth": signedIn(me),
    "GET /settings/general": GENERAL,
    ...more,
  });
  await page.fill(ADDRESS, TOLD);
  return page;
}

// end has their session end, which the next thing that a page asks says.
async function end(page: Opened): Promise<void> {
  Object.assign(page.server.answers, { "GET /status": refuse(401, "Sign in first."), "GET /auth": NOBODY });
  await call("GET", "/status").catch(() => undefined);
  await settled();
}

// lets has the server let somebody in, who can ask it everything from then on.
function lets(page: Opened, me: Me): void {
  Object.assign(page.server.answers, { "GET /status": STATUS, "POST /auth/sign-in": me });
}

const title = (page: Opened): string => page.app.get("dialog h2").text();
const seen = (page: Opened): boolean => !page.app.get(".nb-frame").classes("invisible");

describe("what is not saved when a session ends", () => {
  afterEach(() => vi.useRealTimers());

  it("is still there when they are signed in again, and can be saved then", async () => {
    const page = await changed({ "POST /auth/sign-in": refuse(401, "That name and that password don’t go together.") });
    expect(seen(page)).toBe(true);
    await end(page);
    expect(title(page)).toBe("Sign in to go on");
    expect(seen(page), "somebody else may pass by").toBe(false);
    expect(page.at()).toBe("/settings/general");
    expect(page.field("Username").value).toBe("alice");
    expect(document.activeElement).toBe(page.field("Password"));

    await page.fill("Password", "a guess at it");
    await page.press("Sign in");
    expect(page.app.get("dialog [role=alert]").text()).toBe("That name and that password don’t go together.");
    expect(page.field("Password").value).toBe("");

    lets(page, ALICE);
    await page.fill("Password", "correct horse battery");
    await page.press("Sign in");
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(seen(page)).toBe(true);
    expect(page.field(ADDRESS).value).toBe(TOLD);

    page.server.answers["PATCH /settings/general"] = GENERAL;
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /settings/general", { public_url: TOLD });
  });

  it("is nobody else’s", async () => {
    const page = await changed();
    await end(page);
    lets(page, { ...ALICE, id: 7, username: "cora" });
    await page.fill("Username", "cora");
    await page.fill("Password", "correct horse battery");
    await page.press("Sign in");
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(page.at()).toBe("/settings/general");
    expect(page.field(ADDRESS).value, "what alice wrote").toBe("");
  });

  it("waits while they sign in at their provider, in another tab", async () => {
    vi.useFakeTimers();
    const ways = [{ kind: "oidc", name: "Sign in with Example" }];
    const page = await changed({ "GET /auth": { ...signedIn({ source: "oidc" }), ways } });
    await end(page);
    expect(page.field("Username").value, "who has no password here").toBe("");
    const button = page.app.get("dialog a");
    expect([button.text(), button.attributes("target")]).toEqual(["Sign in with Example", "_blank"]);

    delete page.server.answers["GET /auth"]; // a server that is away for a moment changes nothing
    await vi.advanceTimersByTimeAsync(3000);
    page.server.answers["GET /auth"] = NOBODY;
    await vi.advanceTimersByTimeAsync(3000);
    expect(title(page)).toBe("Sign in to go on");
    lets(page, ALICE);
    page.server.answers["GET /auth"] = signedIn({ source: "oidc" });
    await vi.advanceTimersByTimeAsync(3000);
    await settled();
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(page.field(ADDRESS).value).toBe(TOLD);
  });
});

describe("what is not saved while the server starts again", () => {
  afterEach(() => vi.useRealTimers());

  it("stays, whatever the proxy in front of it says meanwhile", async () => {
    vi.useFakeTimers();
    const page = await changed();
    const { answers } = page.server;
    const there = { ...answers };
    answers["GET /status"] = new Response("<h1>Bad gateway</h1>", { status: 502 });
    await vi.advanceTimersByTimeAsync(10_000);
    for (const request of Object.keys(there)) answers[request] = new Response("404 page not found\n", { status: 404 });
    await vi.advanceTimersByTimeAsync(20_000);
    expect(page.field(ADDRESS).value).toBe(TOLD);
    expect(page.app.find(".nb-stale").exists(), "it is said that nobody answers").toBe(true);

    Object.assign(answers, there);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(page.field(ADDRESS).value).toBe(TOLD);
    expect(page.app.find(".nb-stale").exists()).toBe(false);
  });
});

describe("somebody who signs out", () => {
  it("is asked first where something is not saved", async () => {
    const page = await changed({ "POST /auth/sign-out": undefined });
    await page.press("Sign out");
    expect(title(page)).toBe("Leave without saving?");
    await page.press("Cancel");
    expect(page.field(ADDRESS).value).toBe(TOLD);
    expect(page.server.asked).not.toHaveBeenCalledWith("POST /auth/sign-out");

    await page.press("Sign out");
    await page.press("Leave");
    expect(page.server.asked).toHaveBeenCalledWith("POST /auth/sign-out");
    expect(page.at()).toBe("/login");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

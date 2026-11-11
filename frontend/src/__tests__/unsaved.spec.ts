// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { gone, openApp, settled, type Opened } from "@/__tests__/app";
import { ALICE, NOBODY, refuse, signedIn, STATUS, type Answer } from "@/__tests__/server";
import { call } from "@/api/http";
import type { General } from "@/features/server-settings/api";
import type { Me } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";

const GENERAL: General = {
  settings: { public_url: "", trusted_proxies: "", log_level: "info", log_requests: "true" },
  proxy: null,
  metrics: { token: false, made_at: null },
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
const HTTPS = {
  settings: { https_enabled: "false", https_addr: "", https_redirect: "false" },
  certificate: null,
  status: "off",
  port: 0,
  why: "",
};
const ADDRESS = "Address machines are told";
const TOLD = "http://10.20.0.5:8080";

// changed is a page with something on it that is not saved.
async function changed(more: Record<string, Answer> = {}, me: Partial<Me> = {}): Promise<Opened> {
  const page = await openApp("/settings/general", {
    "GET /health": { status: "ok", version: "1.2.3" },
    "GET /auth": signedIn(me),
    "GET /settings/general": GENERAL,
    "GET /settings/https": HTTPS,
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

  it("stays though they may do less by now, until they have undone it", async () => {
    vi.useFakeTimers();
    const page = await changed();
    await end(page);
    lets(page, { ...ALICE, role: "operator" });
    page.server.answers["GET /auth"] = signedIn({ role: "operator" });
    await page.fill("Password", "correct horse battery");
    await page.press("Sign in");
    await vi.advanceTimersByTimeAsync(20_000);
    expect(page.field(ADDRESS).value).toBe(TOLD);
    await page.press("Undo");
    await vi.advanceTimersByTimeAsync(10_000);
    await settled();
    expect(page.app.get("h1").text()).toBe("This page is for admins");
  });

  it("stays for whoever was given a password, and they choose their own once they leave it", async () => {
    const page = await changed();
    await end(page);
    lets(page, { ...ALICE, must_change_password: true });
    await page.fill("Password", "what an admin chose");
    await page.press("Sign in");
    expect(page.field(ADDRESS).value).toBe(TOLD);
    await page.app.get('.nb-side a[href="/settings/account"]').trigger("click");
    await settled();
    await page.press("Leave");
    expect(page.at()).toBe("/first-password?next=/settings/account");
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

// The page finds that out by itself: the status, which it reads every few seconds, says who asks.
describe("a page that is open while", () => {
  const CORA = { id: 7, username: "cora", full_name: "Cora Lindqvist" };
  const first = { code: "password_change_required" };
  const who = (page: Opened): string => page.app.get(".nb-side-foot button").text();
  const pass = async (): Promise<void> => {
    await vi.advanceTimersByTimeAsync(10_000);
    await settled();
  };
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("somebody else signs in in another tab is theirs then, without what the one before wrote or was told", async () => {
    const page = await changed();
    useToastsStore().failed("web01 is not saved.");
    expect(who(page)).toBe("alice");
    page.server.answers["GET /auth"] = signedIn(CORA);
    await pass();
    expect([who(page), page.at()]).toEqual(["cora", "/settings/general"]);
    expect(page.field(ADDRESS).value).toBe("");
    expect(page.app.find("dialog").exists(), "it is not for cora to say whether to leave it").toBe(false);
    expect(page.app.findAll(".toast")).toHaveLength(0);
  });

  it("somebody signs in who may not see it says so", async () => {
    const page = await changed();
    page.server.answers["GET /auth"] = signedIn({ ...CORA, role: "viewer" });
    await pass();
    expect(page.app.get("h1").text()).toBe("This page is for admins");
    expect(page.app.text()).toContain("You are signed in as cora, a viewer.");
  });

  it("somebody signs in who has to choose a password first has them do that", async () => {
    const page = await changed();
    page.server.answers["GET /auth"] = signedIn({ ...CORA, must_change_password: true });
    page.server.answers["GET /status"] = refuse(403, "Choose a password of your own first.", first);
    await pass();
    expect(page.at()).toBe("/first-password?next=/settings/general");
    expect(page.app.text()).toContain("Signed in as cora");
  });

  it("they are given a password, and choose their own in another tab, leads on after that", async () => {
    const page = await openApp("/no/such/page", { "GET /auth": signedIn() });
    page.server.answers["GET /auth"] = signedIn({ must_change_password: true });
    page.server.answers["GET /status"] = refuse(403, "Choose a password of your own first.", first);
    await pass();
    page.server.answers["GET /auth"] = signedIn();
    page.server.answers["GET /status"] = STATUS;
    await pass();
    await page.router.push("/settings/account");
    expect(page.at()).toBe("/settings/account");
  });

  it("they are given another role has what goes with that", async () => {
    const page = await openApp("/no/such/page", { "GET /auth": signedIn({ role: "viewer" }) });
    const add = (): boolean => page.app.find('.nb-side a[href="/settings/users"]').exists();
    await page.router.push("/settings/account");
    await settled();
    expect(add()).toBe(false);
    page.server.answers["GET /auth"] = signedIn();
    await pass();
    expect(add()).toBe(true);
    page.server.answers["GET /auth"] = signedIn({ role: "viewer" });
    await pass();
    expect([add(), page.at()]).toEqual([false, "/settings/account"]);
  });

  it("they are given another role keeps a window that is open, until that is closed", async () => {
    const page = await openApp("/settings/tokens", { "GET /auth": signedIn(), "GET /tokens": { items: [] } });
    await page.press("Make a token");
    await page.fill("What will use it", "Rack labels");
    page.server.answers["GET /auth"] = signedIn({ role: "viewer" });
    await pass();
    expect(page.field("What will use it").value).toBe("Rack labels");
    await page.press("Cancel");
    await pass();
    expect(page.app.find('.nb-side a[href="/settings/users"]').exists()).toBe(false);
  });

  it("they are given another role keeps what is not saved, until that is saved or undone", async () => {
    const page = await changed();
    page.server.answers["GET /auth"] = signedIn({ role: "operator" });
    const asks = (): number => page.server.asked.mock.calls.filter(([one]) => one === "GET /auth").length;
    const before = asks();
    await pass();
    expect([page.field(ADDRESS).value, asks()]).toEqual([TOLD, before]);
    page.server.answers["PATCH /settings/general"] = refuse(403, "This takes an admin.");
    await page.press("Save");
    expect(page.app.get(".toast").text()).toContain("This takes an admin.");
    expect(page.field(ADDRESS).value).toBe(TOLD);
    await page.press("Undo");
    await pass();
    expect(page.app.get("h1").text()).toBe("This page is for admins");
  });
});

// The router has the browser do that where the script of the page is gone.
describe("leaving what is not saved for a page that the browser loads", () => {
  const closes = (): boolean => window.dispatchEvent(new Event("beforeunload", { cancelable: true })); // unasked
  async function leave(page: Opened): Promise<void> {
    await page.app.get('.nb-side a[href="/settings/users"]').trigger("click");
    await settled();
    expect([title(page), page.loaded]).toEqual(["Leave without saving?", []]);
    await page.press("Leave");
  }

  it("is asked about by the page, and not by the browser as well", async () => {
    gone("settings-users");
    const page = await changed();
    expect(closes()).toBe(false);
    await leave(page);
    expect(page.loaded).toEqual(["/settings/users"]);
    expect(closes()).toBe(true);
    expect(closes(), "they are still here, because of something else that the browser asked about").toBe(false);
  });

  it("is asked about again after the server was away, and nothing of it is lost", async () => {
    gone("settings-users");
    const page = await changed();
    delete page.server.answers["GET /health"];
    await leave(page);
    expect([page.loaded, page.at(), page.field(ADDRESS).value]).toEqual([[], "/settings/general", TOLD]);
    expect(closes()).toBe(false);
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

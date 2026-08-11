// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { gone, openApp, settled, type Opened } from "@/__tests__/app";
import { NOBODY, refuse, signedIn, type Answer } from "@/__tests__/server";
import { useToastsStore } from "@/stores/toasts";

const HERE = "/no/such/page";
const open = (address = HERE, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(address, { "GET /health": { status: "ok", version: "1.2.3" }, "GET /auth": signedIn(), ...more });

async function follow(page: Opened, address: string): Promise<void> {
  await page.app.get(`.nb-side a[href="${address}"]`).trigger("click");
  await settled();
}

const said = (): (string | undefined)[][] => useToastsStore().items.map((toast) => [toast.words, toast.more]);

describe("a page whose script is gone", () => {
  it("is loaded anew by the browser, at the whole address, and the one that is open stays until then", async () => {
    gone("groups");
    gone("machines");
    const page = await open();
    await follow(page, "/groups");
    expect([page.loaded, page.at(), said()]).toEqual([["/groups"], HERE, []]);
    void page.router.push({ name: "machines", query: { q: "web" }, hash: "#3" });
    await settled();
    expect(page.loaded).toEqual(["/groups", "/machines?q=web#3"]);
  });

  it("is loaded anew as well while Netboot is not well, because then the page can say so", async () => {
    gone("groups");
    const page = await open(HERE, { "GET /health": refuse(503, "The database does not answer.") });
    await follow(page, "/groups");
    expect(page.loaded).toEqual(["/groups"]);
  });

  it("is so for the sign-in page too, and nobody is told that they are still signed in", async () => {
    gone("sign-in");
    const page = await open(HERE, { "POST /auth/sign-out": undefined });
    page.server.answers["GET /auth"] = NOBODY;
    await page.press("Sign out");
    expect([page.loaded, said()]).toEqual([["/login"], []]);
  });

  it("says so where the tab has only just been loaded, which did not help then, and the others can be gone to", async () => {
    gone("groups");
    const page = await open("/groups", { "GET /templates": { items: [] } });
    const words = ["This page did not open.", "Not all of it came from the server. Loading it again may help."];
    expect([page.loaded, said()]).toEqual([[], [words]]);
    await follow(page, "/templates");
    expect([page.at(), page.app.get("h1").text()]).toEqual(["/templates", "Templates"]);
    await follow(page, "/groups");
    expect(page.loaded).toEqual(["/groups"]);
  });

  it("does not take anybody away from where they have gone meanwhile", async () => {
    gone("groups");
    let answer: (health: object) => void = () => undefined;
    const page = await open(HERE, { "GET /health": () => new Promise((resolve) => (answer = resolve)) });
    await follow(page, "/groups");
    await follow(page, "/settings/account");
    expect(page.at()).toBe("/settings/account");
    answer({ status: "ok", version: "1.2.3" });
    await settled();
    expect([page.loaded, page.at()]).toEqual([[], "/settings/account"]);
  });
});

describe("a server that is away when a script is asked for", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("is waited for on the page that is open", async () => {
    gone("groups");
    const page = await open();
    const { "GET /health": health, "GET /status": status } = page.server.answers;
    delete page.server.answers["GET /health"];
    delete page.server.answers["GET /status"];
    await follow(page, "/groups");
    await vi.advanceTimersByTimeAsync(1000);
    expect([page.loaded, page.at()]).toEqual([[], HERE]);
    expect(page.app.get("main [role=alert] h2").text()).toBe("Netboot does not answer");
    Object.assign(page.server.answers, { "GET /health": health, "GET /status": status });
    await vi.advanceTimersByTimeAsync(5000);
    expect(page.app.find("main [role=alert]").exists()).toBe(false);
    await follow(page, "/groups");
    expect([page.loaded, said()]).toEqual([["/groups"], []]);
  });

  it("is told of once where nobody knows yet who is there", async () => {
    gone("groups");
    const page = await openApp("/groups", {});
    expect([page.app.get("h1").text(), said()]).toEqual(["Netboot does not answer", []]);
  });
});

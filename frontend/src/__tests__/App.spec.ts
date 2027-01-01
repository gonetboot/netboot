// SPDX-License-Identifier: Apache-2.0

import { flushPromises } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";

import { gone, openApp, settled } from "@/__tests__/app";
import { NOBODY, refuse, signedIn } from "@/__tests__/server";
import { call } from "@/api/http";
import { usePageTitle } from "@/composables/usePageTitle";

const HEALTH = { "GET /health": { status: "ok", version: "1.2.3" } };

describe("the tab", () => {
  it("is named after its page: by the route, or by the page once it knows", async () => {
    const { router } = await openApp("/", { "GET /auth": signedIn() });
    expect(document.title).toBe("Overview · Netboot");
    const name = ref("web-01");
    const Named = defineComponent({
      setup() {
        usePageTitle(name);
        return () => h("p");
      },
    });
    router.addRoute({ path: "/named", component: Named, meta: { title: "Machine" } });
    await router.push("/named");
    await flushPromises();
    expect(document.title).toBe("web-01 · Netboot");
    name.value = "web-02";
    await flushPromises();
    expect(document.title).toBe("web-02 · Netboot");
    await router.push("/no/such/page");
    await flushPromises();
    expect(document.title).toBe("Nothing here · Netboot");
  });
});

describe("a page that is not to be had", () => {
  it("is one that does not exist", async () => {
    const { app } = await openApp("/no/such/page", { "GET /auth": signedIn() });
    expect(app.get("h1").text()).toBe("There is nothing here");
  });

  it("is one for others, which says who they are and who is asking", async () => {
    const { app, router } = await openApp("/", { "GET /auth": signedIn({ username: "ben", role: "viewer" }) });
    const page = { template: "<h1>A page</h1>" };
    router.addRoute({ path: "/settings/users", component: page, meta: { role: "admin" } });
    router.addRoute({ path: "/settings/install", component: page, meta: { role: "operator" } });
    await router.push("/settings/users");
    await settled();
    expect(app.get("h1").text()).toBe("This page is for admins");
    expect(app.text()).toContain("You are signed in as ben, a viewer.");
    await router.push("/settings/install");
    await settled();
    expect(app.get("h1").text()).toBe("This page is for operators and admins");
  });
});

describe("a session that ends while a page is open", () => {
  it("leads to signing in, and from there back to the page", async () => {
    const page = await openApp("/no/such/page", {
      ...HEALTH,
      "GET /auth": signedIn(),
      "GET /machines": refuse(401, "Sign in first."),
      "POST /auth/sign-in": refuse(401, "That name and that password don’t go together."),
    });
    await call("GET", "/machines").catch(() => undefined);
    await settled();
    expect(page.at()).toBe("/login?next=/no/such/page");
    await page.fill("Username", "alice");
    await page.fill("Password", "a guess at it");
    await page.press("Sign in");
    expect(page.at(), "a wrong password is no session that ends").toBe("/login?next=/no/such/page");
  });
});

describe("a server that cannot say who is there", () => {
  it("is asked again once it answers, and the page comes by itself", async () => {
    vi.useFakeTimers();
    try {
      const page = await openApp("/no/such/page", {});
      expect(page.app.get("h1").text()).toBe("Netboot does not answer");
      expect(page.app.find(".nb-side").exists()).toBe(false);
      Object.assign(page.server.answers, { ...HEALTH, "GET /auth": signedIn() });
      await vi.advanceTimersByTimeAsync(1000);
      await settled();
      expect(page.app.get("h1").text()).toBe("There is nothing here");
      expect(page.app.find(".nb-side").exists()).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });

  it("leads to the page that was asked for, though the script of that did not come either", async () => {
    vi.useFakeTimers();
    try {
      const script = gone("groups");
      const page = await openApp("/groups?q=web", {});
      expect(page.app.get("h1").text()).toBe("Netboot does not answer");
      script.mockReset();
      Object.assign(page.server.answers, { ...HEALTH, "GET /auth": signedIn(), "GET /groups": { items: [] } });
      await vi.advanceTimersByTimeAsync(1000);
      await settled();
      expect([page.at(), page.app.get("h1").text()]).toEqual(["/groups?q=web", "Groups"]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("says what is wrong with it when it knows, and is asked again at the press of a button", async () => {
    const page = await openApp("/", { ...HEALTH, "GET /auth": refuse(500, "The database does not answer.") });
    expect(page.app.get("h1").text()).toBe("Something is wrong with Netboot");
    expect(page.app.text()).toContain("The database does not answer.");
    page.server.answers["GET /auth"] = NOBODY;
    await page.press("Try now");
    expect(page.app.get("h1").text()).toBe("Sign in to Netboot");
  });
});

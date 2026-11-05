// SPDX-License-Identifier: Apache-2.0

import { afterEach, describe, expect, it } from "vitest";
import { START_LOCATION, type RouteLocationNormalized } from "vue-router";

import { focusMain, scrollBehavior } from "@/router";
import { routes } from "@/router/routes";

const at = (path: string, hash = ""): RouteLocationNormalized => ({ ...START_LOCATION, path, hash });

describe("the routes", () => {
  it("keep their names, which links use", () => {
    expect(routes.map((r) => r.name)).toEqual([
      "sign-in",
      "setup",
      "first-password",
      "overview",
      "activity",
      "machines",
      "machine",
      "machine-edit",
      "groups",
      "group",
      "group-activity",
      "networks",
      "network",
      "boot-entries",
      "boot-entry",
      "media",
      "templates",
      "template",
      "snippet",
      "settings",
      "settings-account",
      "settings-sessions",
      "settings-tokens",
      "settings-api",
      "settings-general",
      "settings-network-boot",
      "settings-install",
      "settings-logs",
      "settings-users",
      "settings-user",
      "settings-sign-in",
      "settings-way",
      "not-found",
    ]);
  });
  // This reads all there is, which takes a while on a computer that is busy.
  it("have a page each, or lead to one", { timeout: 60_000 }, async () => {
    for (const route of routes.filter((one) => !one.redirect)) {
      const { default: page } = await (route.component as () => Promise<{ default: unknown }>)();
      expect(page, String(route.name)).toBeTruthy();
    }
  });
});

describe("where a page is on the screen", () => {
  it("is its top for a new one, and where it was left for one gone back to", () => {
    expect(scrollBehavior(at("/b"), at("/a"), null)).toEqual({ top: 0 });
    expect(scrollBehavior(at("/b"), at("/a"), { left: 0, top: 300 })).toEqual({ left: 0, top: 300 });
    expect(scrollBehavior(at("/b", "#part"), at("/a"), null)).toEqual({ el: "#part" });
    expect(scrollBehavior(at("/a"), at("/a"), null)).toBe(false);
  });

  it("stays where it is when what the page is about is called something else", () => {
    const called = (name: string, hash = ""): ReturnType<typeof at> => ({ ...at(`/${name}`, hash), meta: { id: 5 } });
    expect(scrollBehavior(called("web09"), called("web01"), null)).toBe(false);
    expect(scrollBehavior(called("web09", "#main"), called("web01", "#main"), null)).toBe(false);
    expect(scrollBehavior(called("web01", "#main"), called("web01"), null)).toEqual({ el: "#main" });
  });
});

describe("the focus", () => {
  afterEach(() => (document.body.innerHTML = ""));

  it("goes to the page, unless the page has it", async () => {
    document.body.innerHTML = '<a href="#">menu</a><main id="main" tabindex="-1"><input /></main>';
    const main = document.getElementById("main")!;
    await focusMain(at("/b"), START_LOCATION);
    await focusMain(at("/a"), at("/a"));
    expect(document.activeElement, "on the first page, and when only the query changes").toBe(document.body);
    await focusMain(at("/b"), at("/a"));
    expect(document.activeElement).toBe(main);
    main.querySelector("input")!.focus();
    await focusMain(at("/c"), at("/b"));
    expect(document.activeElement).toBe(main.querySelector("input"));
  });
});

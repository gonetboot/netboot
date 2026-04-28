// SPDX-License-Identifier: Apache-2.0

import { flushPromises } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { signedIn } from "@/__tests__/server";
import { useConnectionStore } from "@/stores/connection";
import { useSessionStore } from "@/stores/session";
import { useThemeStore } from "@/stores/theme";

const page = { template: "<h1>A page</h1>" };
const open = (address: string): Promise<Opened> =>
  openApp(address, { "GET /auth": signedIn(), "GET /sessions": { items: [] }, "GET /tokens": { items: [] } });

describe("the menu", () => {
  it("marks the part that the page belongs to, and none for a page that belongs to none", async () => {
    const { app, router } = await open("/");
    router.addRoute({ path: "/of-it", component: page, meta: { part: "overview" } });
    const marked = (): string[] => app.findAll(".nb-side [aria-current=page]").map((link) => link.text());
    await router.push("/of-it");
    expect(marked()).toEqual(["Overview"]);
    await router.push("/no/such/page");
    await settled();
    expect(marked()).toEqual([]);
  });

  it("is that of the settings while somebody is in them, with the way back", async () => {
    const { app, router, at } = await open("/");
    const menu = app.get("nav.nb-side");
    expect(menu.attributes("aria-label")).toBe("Main");
    await menu.get(".nb-side-foot a").trigger("click");
    await settled();
    expect(at()).toBe("/settings/account");
    expect(menu.attributes("aria-label")).toBe("Settings");
    expect(menu.findAll(".nb-side-title").map((title) => title.text())).toEqual(["Your account", "Server"]);
    expect(menu.findAll("a.nb-entry").map((link) => link.text())).toEqual([
      "Settings",
      "Profile",
      "Sessions",
      "API tokens",
      "General",
      "Network boot",
      "Install defaults",
      "Logs",
      "Users",
      "Sign-in",
    ]);
    expect(menu.get("[aria-current=page]").text()).toBe("Profile");
    await menu.get("a.nb-entry").trigger("click");
    await router.isReady();
    await settled();
    expect(at()).toBe("/");
    expect(menu.attributes("aria-label")).toBe("Main");
  });

  it("leaves out what is for others, and what has nothing left in it", async () => {
    const { app, router } = await open("/settings/account");
    const session = useSessionStore();
    const names = (): string[] => app.findAll(".nb-side a.nb-entry").map((link) => link.text());
    for (const name of ["settings-sessions", "settings-tokens"]) {
      router.addRoute({ path: `/${name}`, name, component: page, meta: { role: "operator" } });
    }
    session.me = { ...session.me!, role: "viewer" };
    await nextTick();
    expect(names()).toEqual(["Settings", "Profile"]);
    router.addRoute({ path: "/settings/account", name: "settings-account", component: page, meta: { role: "admin" } });
    session.me = { ...session.me!, role: "viewer" };
    await nextTick();
    expect(names()).toEqual(["Settings"]);
    expect(app.findAll(".nb-side-title")).toHaveLength(0);
  });

  it("has a button for the light and the dark", async () => {
    const { app } = await open("/");
    const theme = useThemeStore();
    const before = theme.dark;
    await app.get(".nb-side [aria-label='Light or dark']").trigger("click");
    expect(theme.dark).toBe(!before);
  });
});

describe("the dock of a phone", () => {
  it("has what it has no room for behind More, and is marked there for a page that is not in it", async () => {
    const { app, router } = await open("/no/such/page");
    const more = app.get(".nb-dock button");
    expect(more.classes()).toContain("active");
    await more.trigger("click");
    expect(app.get("dialog").attributes("open")).toBeDefined();
    expect(app.get("dialog h2").text()).toBe("More");
    expect(app.get("dialog .nb-row").text()).toBe("alice Alice Moreau, an admin");
    await router.push("/");
    await settled();
    expect(app.find("dialog").exists()).toBe(false);
    expect(more.classes()).not.toContain("active");
  });

  it("leads to the settings and back, and begins there on one of their pages", async () => {
    const { app, press, at } = await open("/");
    await app.get(".nb-dock button").trigger("click");
    await press("Settings");
    expect(app.get("dialog h2").text()).toBe("Settings");
    expect(document.activeElement, "the button is gone that had the keyboard").toBe(app.get("dialog").element);
    await press("Everything else");
    expect(app.get("dialog h2").text()).toBe("More");
    await press("Settings");
    await app.get("dialog .nb-apps a[href='/settings/sessions']").trigger("click");
    await settled();
    expect(at()).toBe("/settings/sessions");
    expect(app.find("dialog").exists()).toBe(false);
    await app.get(".nb-dock button").trigger("click");
    expect(app.get("dialog h2").text()).toBe("Settings");
    expect(app.get("dialog [aria-current=page]").text()).toBe("Sessions");
  });
});

describe("a server that does not answer", () => {
  it("is told of over the page, which stays, with since when, and a way to try at once", async () => {
    const { app } = await open("/no/such/page");
    const connection = useConnectionStore();
    expect(app.find("[role=alert]").exists()).toBe(false);
    connection.lost = new Date("2000-12-23T14:31:00");
    await nextTick();
    expect(app.get("[role=alert]").text()).toContain("Netboot does not answer");
    expect(app.get("[role=alert] p").text()).toMatch(/This is how things were at (2:31\sPM|14:31)\./);
    expect(app.get(".nb-stale h1").text()).toBe("There is nothing here");

    const asked = Promise.withResolvers<void>();
    const ask = vi.spyOn(connection, "ask").mockReturnValue(asked.promise);
    const button = app.get("[role=alert] button");
    await button.trigger("click");
    expect(ask).toHaveBeenCalledOnce();
    expect(button.attributes("disabled")).toBeDefined();
    asked.resolve();
    await flushPromises();
    expect(button.attributes("disabled")).toBeUndefined();
  });
});

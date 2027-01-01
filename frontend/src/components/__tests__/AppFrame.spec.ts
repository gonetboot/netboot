// SPDX-License-Identifier: Apache-2.0

import { flushPromises } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn, STATUS } from "@/__tests__/server";
import { call } from "@/api/http";
import { useConnectionStore } from "@/stores/connection";
import { useSessionStore } from "@/stores/session";
import { useStatusStore, type Status } from "@/stores/status";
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
      "API docs",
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
    for (const name of ["settings-sessions", "settings-tokens", "settings-api"]) {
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

describe("what the menu says beside every page", () => {
  const FEW = { ...STATUS, counts: { ...STATUS.counts, networks: 3, boot_entries: 1200 } };
  const counts = ({ app }: Opened): string[] => app.findAll(".nb-side a:has(> small)").map((link) => link.text());

  it("is how many there are, of what there is any", async () => {
    const page = await open("/");
    expect(counts(page)).toEqual([]);
    page.server.answers["GET /status"] = FEW;
    page.server.answers["DELETE /machines/1"] = undefined;
    await call("DELETE", "/machines/1");
    await vi.waitFor(() => expect(counts(page), "as soon as something was changed").toHaveLength(2));
    expect(counts(page)).toEqual(["Networks3", "Boot entries1,200"]);
  });

  it("is read again while the page is open, and stays as it was for as long as nobody can say", async () => {
    vi.useFakeTimers();
    try {
      const page = await openApp("/no/such/page", { "GET /auth": signedIn(), "GET /status": FEW });
      expect(counts(page)).toHaveLength(2);
      page.server.answers["GET /status"] = refuse(500, "The database does not answer.");
      await vi.advanceTimersByTimeAsync(10_000);
      expect(counts(page)).toHaveLength(2);
      page.server.answers["GET /status"] = STATUS;
      await vi.advanceTimersByTimeAsync(10_000);
      expect(counts(page)).toEqual([]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("is what does not run, which leads to the overview", async () => {
    const page = await openApp("/no/such/page", {
      "GET /auth": signedIn(),
      "GET /status": { ...STATUS, tftp: { status: "failed", ports: [], why: "Something else uses its port." } },
    });
    const scroll = vi.spyOn(window, "scrollTo");
    const alarm = page.app.get(".nb-side .nb-alarm");
    expect(alarm.text()).toBe("TFTP is not running");
    await alarm.trigger("click");
    await settled();
    expect(page.at()).toBe("/");
    scroll.mockClear();
    await alarm.trigger("click");
    expect(scroll, "for whoever is there already").toHaveBeenCalledWith({ top: 0 });

    const more = page.app.get(".nb-dock button");
    expect(more.text()).toBe("MoreSomething is wrong");
    await more.trigger("click");
    await page.app.get("dialog .nb-alarm").trigger("click");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("is that bootloaders are missing, once there are machines that load them", async () => {
    const lacking = (missing: number, machines = 24): Status => ({
      ...STATUS,
      counts: { ...STATUS.counts, machines },
      bootloaders: { all: 5, missing },
    });
    const page = await openApp("/no/such/page", { "GET /auth": signedIn(), "GET /status": lacking(2, 0) });
    const alarms = async (status: Status): Promise<string[][]> => {
      page.server.answers["GET /status"] = status;
      await useStatusStore().read();
      return page.app.findAll(".nb-side .nb-alarm").map((one) => [one.text(), one.attributes("href")!]);
    };
    expect(page.app.find(".nb-alarm").exists(), "they are still the first thing to get").toBe(false);
    expect(await alarms(lacking(1))).toEqual([["1 bootloader is missing", "/media"]]);
    const down = {
      ...lacking(2),
      tftp: { status: "failed" as const, ports: [], why: "Something else uses its port." },
    };
    expect(await alarms(down)).toEqual([
      ["TFTP is not running", "/"],
      ["2 bootloaders are missing", "/media"],
    ]);
  });

  it("asks nothing more of a server that nobody is signed in to", async () => {
    vi.useFakeTimers();
    try {
      const asked = vi.fn(() => refuse(401, "Sign in first."));
      const page = await openApp("/no/such/page", { "GET /auth": signedIn(), "POST /auth/sign-out": undefined });
      page.server.answers["GET /status"] = asked;
      await useSessionStore().signOut();
      await vi.advanceTimersByTimeAsync(60_000);
      expect(asked).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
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

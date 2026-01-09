// SPDX-License-Identifier: Apache-2.0

import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import AppFrame from "@/components/AppFrame.vue";
import { useConnectionStore } from "@/stores/connection";
import { useThemeStore } from "@/stores/theme";

const page = { template: "<h1>A page</h1>" };
async function frame(path: string): Promise<{ frame: VueWrapper; router: Router }> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "overview", component: page },
      { path: "/of-it", name: "of-it", component: page, meta: { part: "overview" } },
      { path: "/other", name: "other", component: page },
    ],
  });
  await router.push(path);
  const wrapper = mount(AppFrame, {
    global: { plugins: [router] },
    slots: { default: "<h1>A page</h1>" },
    attachTo: document.body,
  });
  await flushPromises();
  return { frame: wrapper, router };
}

describe("the menu", () => {
  it("marks the part that the page belongs to, and none for a page that belongs to none", async () => {
    const { frame: at, router } = await frame("/of-it");
    const marked = (): string[] => at.findAll(".nb-side [aria-current=page]").map((link) => link.text());
    expect(marked()).toEqual(["Overview"]);
    await router.push("/other");
    expect(marked()).toEqual([]);
  });

  it("has a button for the light and the dark", async () => {
    const theme = useThemeStore();
    const { frame: at } = await frame("/");
    const before = theme.dark;
    await at.get(".nb-side [aria-label='Light or dark']").trigger("click");
    expect(theme.dark).toBe(!before);
  });
});

describe("the dock of a phone", () => {
  it("has what it has no room for behind More, and is marked there for a page that is not in it", async () => {
    const { frame: at, router } = await frame("/other");
    const more = at.get(".nb-dock button");
    expect(more.classes()).toContain("active");
    await more.trigger("click");
    expect(at.get("dialog").attributes("open")).toBeDefined();
    expect(at.get("dialog h2").text()).toBe("More");
    await router.push("/");
    await nextTick();
    expect(at.find("dialog").exists()).toBe(false);
    expect(more.classes()).not.toContain("active");
  });
});

describe("a server that does not answer", () => {
  it("is told of over the page, which stays, with since when, and a way to try at once", async () => {
    const { frame: at } = await frame("/");
    const connection = useConnectionStore();
    expect(at.find("[role=alert]").exists()).toBe(false);
    connection.lost = new Date("2000-12-23T14:31:00");
    await nextTick();
    expect(at.get("[role=alert]").text()).toContain("Netboot does not answer");
    expect(at.get("[role=alert] p").text()).toMatch(/This is how things were at (2:31\sPM|14:31)\./);
    expect(at.get(".nb-stale h1:last-child").text()).toBe("A page");

    const asked = Promise.withResolvers<void>();
    const ask = vi.spyOn(connection, "ask").mockReturnValue(asked.promise);
    const button = at.get("[role=alert] button");
    await button.trigger("click");
    expect(ask).toHaveBeenCalledOnce();
    expect(button.attributes("disabled")).toBeDefined();
    asked.resolve();
    await flushPromises();
    expect(button.attributes("disabled")).toBeUndefined();
  });
});

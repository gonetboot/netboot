// SPDX-License-Identifier: Apache-2.0

import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { getActivePinia } from "pinia";
import { vi, type Mock } from "vitest";
import { createMemoryHistory, type Router } from "vue-router";

import { serve, STATUS, type Answer, type Server } from "@/__tests__/server";
import App from "@/App.vue";
import { makeRouter } from "@/router";
import { routes } from "@/router/routes";
import { pageOf, type PageOfOne } from "@/utils/pages";

export interface Opened {
  app: VueWrapper;
  router: Router;
  server: Server;
  at: () => string; // the address
  loaded: string[]; // those that the browser was told to load, as if somebody had typed them in
  field: (label: string) => HTMLInputElement;
  fill: (label: string, words: string) => Promise<void>; // and goes on from the field
  press: (button: string) => Promise<void>; // and waits for what comes of it
}

// settled waits for what is under way: requests, and pages that are being fetched.
export async function settled(): Promise<void> {
  await flushPromises();
  await vi.dynamicImportSettled();
  await flushPromises();
  // Vue leaves out a handler that is no older than what happens, and where the clock stands still none of them is.
  if (vi.isFakeTimers()) vi.advanceTimersByTime(1);
}

// gone has the script of a page not come, as after an update, when the server has another name for it than this tab.
export function gone(name: string): Mock {
  vi.spyOn(console, "error").mockImplementation(() => undefined); // which is told
  const route = routes.find((one) => one.name === name) as { component: () => Promise<unknown> };
  return vi.spyOn(route, "component").mockRejectedValue(new TypeError("Failed to fetch dynamically imported module"));
}

// linked has the app know the number of whatever the server has, as if a link had led there. What it does without one is
// tested by itself (PageFound).
const PAGES: Record<string, PageOfOne> = {
  machines: "machine",
  groups: "group",
  networks: "network",
  "boot-entries": "boot-entry",
  templates: "template",
  snippets: "snippet",
  users: "settings-user",
};
function linked(answers: Record<string, Answer>): void {
  for (const [request, answer] of Object.entries(answers)) {
    const [, list, id] = /^GET \/([a-z-]+)\/(\d+)$/.exec(request) ?? [];
    const { name, username } = (answer ?? {}) as { name?: string; username?: string };
    const called = username ?? name;
    if (list && list in PAGES && called) pageOf(PAGES[list]!, { id: Number(id), name: called });
  }
}

// openApp opens the whole of it at an address, as a browser does, with a server that gives these answers.
export async function openApp(address: string, answers: Record<string, Answer>): Promise<Opened> {
  const server = serve({ "GET /status": STATUS, ...answers });
  linked(answers);
  const history = createMemoryHistory();
  history.replace(address);
  const loaded: string[] = [];
  const router = makeRouter(history, (one) => void loaded.push(one)); // which goes there as it is put in
  const app = mount(App, { global: { plugins: [getActivePinia()!, router] }, attachTo: document.body });
  await router.isReady().catch(() => undefined); // it is not when there is no such page to be had
  await settled();

  function field(label: string): HTMLInputElement {
    const found = app.findAll("label").find((one) => one.text() === label);
    if (!found) throw new Error(`there is no field ${label} in: ${app.text()}`);
    return document.getElementById(found.attributes("for")!) as HTMLInputElement;
  }

  async function fill(label: string, words: string): Promise<void> {
    const input = field(label);
    input.focus();
    input.value = words;
    input.dispatchEvent(new Event("input"));
    await flushPromises();
    input.blur();
    await flushPromises();
  }

  async function press(button: string): Promise<void> {
    const found = app.findAll("button").find((one) => one.text() === button);
    if (!found) throw new Error(`there is no button ${button} in: ${app.text()}`);
    // A button of a form sends it, which jsdom only does for a real click. It does not put the keyboard on what is pressed.
    const pressed = found.element as HTMLButtonElement;
    pressed.focus();
    pressed.click();
    await settled();
  }

  return { app, router, server, at: () => router.currentRoute.value.fullPath, loaded, field, fill, press };
}

// SPDX-License-Identifier: Apache-2.0

import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { vi } from "vitest";
import { createMemoryHistory, type Router } from "vue-router";

import { serve, STATUS, type Answer, type Server } from "@/__tests__/server";
import App from "@/App.vue";
import { makeRouter } from "@/router";

export interface Opened {
  app: VueWrapper;
  router: Router;
  server: Server;
  at: () => string; // the address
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

// openApp opens the whole of it at an address, as a browser does, with a server that gives these answers.
export async function openApp(address: string, answers: Record<string, Answer>): Promise<Opened> {
  const server = serve({ "GET /status": STATUS, ...answers });
  const router = makeRouter(createMemoryHistory());
  await router.push(address);
  const app = mount(App, { global: { plugins: [router] }, attachTo: document.body });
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

  return { app, router, server, at: () => router.currentRoute.value.fullPath, field, fill, press };
}

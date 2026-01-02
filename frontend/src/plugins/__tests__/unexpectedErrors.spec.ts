// SPDX-License-Identifier: Apache-2.0

import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";

import { ApiError } from "@/api/http";
import { unexpectedErrors } from "@/plugins/unexpectedErrors";
import { useToastsStore } from "@/stores/toasts";

const said = (): (string | undefined)[][] => useToastsStore().items.map((t) => [t.words, t.more]);
const again = "Loading it again may help.";

beforeEach(() => void vi.spyOn(console, "error").mockImplementation(() => undefined));
afterEach(() => vi.restoreAllMocks());

// The window's listeners are never taken off, as the app is there for as long as the page. So it is put in once.
mount(defineComponent({ render: () => h("div") }), { global: { plugins: [unexpectedErrors] } });

const rejected = (reason: unknown): Event => Object.assign(new Event("unhandledrejection"), { reason });

describe("what nothing caught", () => {
  it("is said on the page when a component throws", async () => {
    const Broken = defineComponent({
      render: () =>
        h("button", {
          onClick: () => {
            throw new Error("x is undefined");
          },
        }),
    });
    await mount(Broken, { global: { plugins: [unexpectedErrors] } }).trigger("click");
    expect(said()).toEqual([["Something went wrong on this page.", again]]);
  });

  it("is said in the server's words when it was the server", () => {
    window.dispatchEvent(rejected(new ApiError(500, "The database is down.")));
    expect(said()).toContainEqual(["The database is down.", undefined]);
  });

  it("is said once when it happens over and over", () => {
    const listeners = said().length;
    for (let i = 0; i < 5; i++)
      window.dispatchEvent(new ErrorEvent("error", { message: "boom", error: new Error("boom") }));
    expect(said().length - listeners).toBeLessThanOrEqual(2); // one for each app this file has put it in
    expect(console.error).toHaveBeenCalled();
  });

  it("is not said when nothing is wrong", () => {
    window.dispatchEvent(rejected(new DOMException("moved on", "AbortError")));
    window.dispatchEvent(
      new ErrorEvent("error", { message: "ResizeObserver loop completed with undelivered notifications." }),
    );
    expect(said()).toEqual([]);
  });
});

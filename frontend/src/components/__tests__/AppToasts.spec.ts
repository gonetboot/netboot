// SPDX-License-Identifier: Apache-2.0

import { mount } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

import AppToasts from "@/components/AppToasts.vue";
import { useToastsStore } from "@/stores/toasts";

afterEach(() => vi.restoreAllMocks());

describe("what is said for a moment", () => {
  it("says what was done, and what went wrong with a way to put it away", async () => {
    const toasts = useToastsStore();
    const box = mount(AppToasts);
    toasts.done("The machine is added.");
    toasts.failed("Something went wrong on this page.", "Loading it again may help.");
    await nextTick();
    expect(box.get("[role=status]").text()).toBe("The machine is added.");
    expect(box.get("[role=status]").find("button").exists()).toBe(false);
    expect(box.get("[role=alert] small").text()).toBe("Loading it again may help.");
    await box.get("[role=alert] button").trigger("click");
    expect(box.find("[role=alert]").exists()).toBe(false);
  });

  it("comes up over a window that has opened since, and not again when one goes", async () => {
    const shown = vi.fn();
    Object.assign(HTMLElement.prototype, { hidePopover: vi.fn(), showPopover: shown });
    const toasts = useToastsStore();
    mount(AppToasts);
    toasts.done("One.");
    await nextTick();
    toasts.failed("Two.");
    await nextTick();
    expect(shown).toHaveBeenCalledTimes(2);
    toasts.dismiss(toasts.items[0]!.id);
    await nextTick();
    expect(shown).toHaveBeenCalledTimes(2);
  });
});

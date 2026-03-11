// SPDX-License-Identifier: Apache-2.0

import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

import CopyButton from "@/components/CopyButton.vue";
import CopyField from "@/components/CopyField.vue";
import { useToastsStore } from "@/stores/toasts";

const field = (): VueWrapper =>
  mount(CopyField, { props: { label: "The token", value: "nba_9vLw" }, attachTo: document.body });

// As in a browser, over HTTPS and over plain HTTP.
function clipboard(writeText?: (words: string) => Promise<void>): void {
  Object.defineProperty(navigator, "clipboard", { value: writeText && { writeText }, configurable: true });
}
function command(copies: () => boolean): void {
  Object.defineProperty(document, "execCommand", { value: copies, configurable: true });
}

afterEach(() => vi.useRealTimers());

describe("something to take along", () => {
  it("is copied at the press of a button, which says so for a moment", async () => {
    vi.useFakeTimers();
    const write = vi.fn<(words: string) => Promise<void>>().mockResolvedValue();
    clipboard(write);
    const at = field();
    expect(at.get("label").attributes("for")).toBe(at.get("input").attributes("id"));
    for (let i = 0; i < 2; i++) {
      await at.get("button").trigger("click");
      await flushPromises();
      expect(at.get("[role=status]").text()).toBe("Copied.");
      expect(at.get("button i").classes()).toContain("bi-check-lg");
    }
    expect(write).toHaveBeenLastCalledWith("nba_9vLw");
    await vi.advanceTimersByTimeAsync(1500);
    expect(at.get("[role=status]").text()).toBe("");
    expect(at.get("button i").classes()).toContain("bi-copy");
  });

  it("has a button with its name on it where there is no field beside it", () => {
    const named = [false, true].map((named) => mount(CopyButton, { props: { value: "#!ipxe", named } }).get("button"));
    expect(named.map((button) => [button.text(), button.attributes("aria-label")])).toEqual([
      ["", "Copy"],
      ["Copy", undefined],
    ]);
  });

  it("is selected as a whole by whoever goes there", async () => {
    const at = field();
    const input = at.get("input");
    await input.trigger("focus");
    const { selectionStart, selectionEnd } = input.element as HTMLInputElement;
    expect([selectionStart, selectionEnd]).toEqual([0, 8]);
  });

  it("is copied the older way where a browser gives no clipboard, and the keyboard stays where it was", async () => {
    clipboard();
    const copied: string[] = [];
    command(() => {
      const area = document.activeElement as HTMLTextAreaElement;
      copied.push(`${area.parentElement!.tagName}: ${area.value.slice(area.selectionStart, area.selectionEnd)}`);
      return true;
    });
    const at = field();
    const button = at.get("button").element as HTMLButtonElement;
    button.focus();
    await at.get("button").trigger("click");
    await flushPromises();
    // Nothing outside of a window can be selected while one is open.
    const window = document.createElement("dialog");
    window.setAttribute("open", "");
    document.body.append(window);
    await at.get("button").trigger("click");
    await flushPromises();
    window.remove();
    expect(copied).toEqual(["BODY: nba_9vLw", "DIALOG: nba_9vLw"]);
    expect(at.get("[role=status]").text()).toBe("Copied.");
    expect(document.activeElement).toBe(button);
    expect(document.querySelector("textarea")).toBeNull();
  });

  it("is to be copied by hand when neither way works", async () => {
    clipboard(() => Promise.reject(new DOMException("It was not allowed.", "NotAllowedError")));
    const ways = [
      () => false,
      (): boolean => {
        throw new Error("There is no such command.");
      },
    ];
    for (const way of ways) {
      command(way);
      const at = field();
      await at.get("button").trigger("click");
      await flushPromises();
      expect(at.get("[role=status]").text()).toBe("");
    }
    expect(useToastsStore().items.map((one) => one.words)).toEqual([
      "This browser would not copy it.",
      "This browser would not copy it.",
    ]);
  });
});

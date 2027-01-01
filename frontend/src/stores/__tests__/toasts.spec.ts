// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useToastsStore } from "@/stores/toasts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

describe("what is said for a moment", () => {
  it("goes by itself when it is good news, and stays when it is not", () => {
    const toasts = useToastsStore();
    toasts.done("Saved.");
    toasts.failed("The disk is full.", "0 bytes free");
    vi.advanceTimersByTime(10_000);
    expect(toasts.items.map((t) => [t.words, t.more, t.bad])).toEqual([["The disk is full.", "0 bytes free", true]]);
    toasts.dismiss(toasts.items[0]!.id);
    expect(toasts.items).toEqual([]);
  });

  it("does not cover the page with what went wrong", () => {
    const toasts = useToastsStore();
    const words = (): string[] => toasts.items.map((toast) => toast.words);
    for (const one of ["1", "2", "1"]) toasts.failed(one);
    expect(words(), "the same again is said once").toEqual(["2", "1"]);
    toasts.done("Saved.");
    toasts.failed("1", "for another reason");
    toasts.failed("3");
    expect(words()).toEqual(["1", "Saved.", "1", "3"]);
  });
});

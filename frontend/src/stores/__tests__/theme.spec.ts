// SPDX-License-Identifier: Apache-2.0

import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { THEME_STORAGE_KEY } from "@/content/app";
import { useThemeStore } from "@/stores/theme";

const drawn = (): string | null => document.documentElement.getAttribute("data-bs-theme");

// system has the system dark or light, and gives back what changes that.
function system(dark: boolean): (dark: boolean) => void {
  let tell: (event: { matches: boolean }) => void = () => undefined;
  vi.spyOn(window, "matchMedia").mockReturnValue({
    matches: dark,
    addEventListener: (_: string, listener: typeof tell) => (tell = listener),
  } as unknown as MediaQueryList);
  return (matches) => tell({ matches });
}

beforeEach(() => {
  localStorage.clear();
  document.head.innerHTML = '<meta name="theme-color" content="" data-light="#fff" data-dark="#000" />';
});
afterEach(() => vi.restoreAllMocks());

describe("the theme", () => {
  it("is the system's until somebody chooses, and follows it", () => {
    const change = system(true);
    useThemeStore().init();
    expect(drawn()).toBe("dark");
    expect(document.querySelector("meta")!.content).toBe("#000");
    change(false);
    expect(drawn()).toBe("light");
  });

  it("is flipped, and stays that way whatever the system does", () => {
    const change = system(false);
    const theme = useThemeStore();
    theme.init();
    theme.flip();
    expect([drawn(), localStorage.getItem(THEME_STORAGE_KEY)]).toEqual(["dark", "dark"]);
    change(true);
    change(false);
    expect(drawn()).toBe("dark");
    setActivePinia(createPinia());
    expect(useThemeStore().dark, "on the next visit").toBe(true);
  });

  it("is the system's again once it is flipped to what the system has", () => {
    system(true);
    const theme = useThemeStore();
    theme.flip();
    expect(theme.mode).toBe("light");
    theme.flip();
    expect([theme.mode, localStorage.getItem(THEME_STORAGE_KEY)]).toEqual(["auto", null]);
  });

  it("works where nothing can be remembered", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("a private window");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("a private window");
    });
    const theme = useThemeStore();
    theme.flip();
    expect(drawn()).toBe("dark");
  });
});

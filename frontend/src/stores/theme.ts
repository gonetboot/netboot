// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, ref } from "vue";

import { THEME_STORAGE_KEY } from "@/content/app";

// Light or dark. It follows the system until somebody chooses, and does again once they choose what the system has.
// index.html does the same before the first frame is drawn, so change both.

type Mode = "auto" | "light" | "dark";

const system = (): MediaQueryList => window.matchMedia("(prefers-color-scheme: dark)");

function stored(): Mode {
  try {
    const value = localStorage.getItem(THEME_STORAGE_KEY);
    return value === "light" || value === "dark" ? value : "auto";
  } catch {
    return "auto"; // a private window may not let us look
  }
}

function remember(mode: Mode): void {
  try {
    if (mode === "auto") localStorage.removeItem(THEME_STORAGE_KEY);
    else localStorage.setItem(THEME_STORAGE_KEY, mode);
  } catch {
    // It holds for this page all the same.
  }
}

export const useThemeStore = defineStore("theme", () => {
  const mode = ref<Mode>(stored());
  const systemDark = ref(system().matches);
  const dark = computed(() => (mode.value === "auto" ? systemDark.value : mode.value === "dark"));

  function apply(): void {
    document.documentElement.setAttribute("data-bs-theme", dark.value ? "dark" : "light");
    const meta = document.querySelector('meta[name="theme-color"]');
    const colour = meta?.getAttribute(dark.value ? "data-dark" : "data-light");
    if (colour) meta?.setAttribute("content", colour);
  }

  // flip goes from light to dark or back.
  function flip(): void {
    const wanted = !dark.value;
    mode.value = wanted === systemDark.value ? "auto" : wanted ? "dark" : "light";
    remember(mode.value);
    apply();
  }

  // init draws the page as it was left, and follows the system from then on.
  function init(): void {
    apply();
    system().addEventListener("change", (event) => {
      systemDark.value = event.matches;
      apply();
    });
  }

  return { mode, dark, flip, init };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useThemeStore, import.meta.hot));
}

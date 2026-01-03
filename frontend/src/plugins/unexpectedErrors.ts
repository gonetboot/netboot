// SPDX-License-Identifier: Apache-2.0

import type { App, Plugin } from "vue";

import { ApiError, errorMessage } from "@/api/http";
import { APP_NAME } from "@/content/app";
import { useToastsStore } from "@/stores/toasts";

// What nothing caught is said on the page as well as in the console, which nobody who uses the page looks at. The same
// thing twice in a row is said once.
const REPEAT_MS = 5000;

export const unexpectedErrors: Plugin = {
  install(app: App): void {
    let last = "";
    let lastAt = -REPEAT_MS;

    function report(error: unknown, where: string): void {
      if (error instanceof DOMException && error.name === "AbortError") return; // the page moved on
      console.error(`${APP_NAME}: ${where}`, error);
      const same = error instanceof Error ? error.message : String(error);
      const now = performance.now();
      if (same === last && now - lastAt < REPEAT_MS) return;
      [last, lastAt] = [same, now];
      useToastsStore().failed(
        errorMessage(error),
        error instanceof ApiError ? undefined : "Loading it again may help.",
      );
    }

    app.config.errorHandler = (error, _instance, info) => report(error, info);
    window.addEventListener("unhandledrejection", (event) => report(event.reason, "a promise nobody waited for"));
    window.addEventListener("error", (event) => {
      // Browsers call it an error when something still changes size after a frame. Nobody has to know.
      if (!event.message.startsWith("ResizeObserver loop")) report(event.error ?? event.message, "a script");
    });
  },
};

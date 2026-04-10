// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { onScopeDispose, shallowReactive, watch } from "vue";

import { ApiError, call, errorMessage } from "@/api/http";
import { useToastsStore } from "@/stores/toasts";

// The images that this browser is sending to the server. That takes minutes, so it is in a store: it goes on while whoever
// sends one looks at other pages. It ends with the tab, and the browser asks before that is closed.

const TOO_LARGE = 413; // which only a proxy says

export const useUploadsStore = defineStore("uploads", () => {
  const toasts = useToastsStore();

  // What ends each of them, by the number of the system that it is the image of.
  const going = shallowReactive(new Map<number, AbortController>());

  // send sends the image of a system that waits for it, and is over once all of it is there or that has failed. It says
  // itself which it was, because the page that began it may not be there any more.
  async function send(system: number, file: File): Promise<void> {
    const stop = new AbortController();
    going.set(system, stop);
    try {
      await call("PUT", `/media/${system}/image`, file, stop.signal);
      toasts.done(`All of ${file.name} is there.`, "This server does the rest by itself, so you can close this tab.");
    } catch (e) {
      const why = stop.signal.aborted ? "" : await reason(system, e);
      if (why) toasts.failed(`${file.name} did not get there.`, why);
    } finally {
      going.delete(system);
    }
  }

  // A server that wants no more of an image hangs up, and all that a browser says then is that nobody answered. Why is known
  // to the system. One that is gone was stopped by somebody, and there is nothing to say of that.
  async function reason(system: number, e: unknown): Promise<string> {
    if (!(e instanceof ApiError) || e.status) {
      const large = e instanceof ApiError && e.status === TOO_LARGE;
      return large ? "A proxy in front of this server lets no file through that is as large as this." : errorMessage(e);
    }
    try {
      const { reason } = await call<{ reason: string }>("GET", `/media/${system}`);
      return reason || "The connection broke off.";
    } catch (now) {
      return now instanceof ApiError && now.status === 404 ? "" : errorMessage(now);
    }
  }

  const stop = (system: number): void => going.get(system)?.abort();

  const ask = (event: BeforeUnloadEvent): void => event.preventDefault();
  const askNoMore = (): void => window.removeEventListener("beforeunload", ask);
  watch(
    () => going.size > 0,
    (some) => (some ? window.addEventListener("beforeunload", ask) : askNoMore()),
  );
  onScopeDispose(askNoMore);

  return { going, send, stop };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useUploadsStore, import.meta.hot));
}

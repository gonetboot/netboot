// SPDX-License-Identifier: Apache-2.0

import { onScopeDispose, ref, watch } from "vue";

// useKeepUp reads something again every few seconds, for a page that shows what is going on. While nobody can see the page
// it rests, and it reads at once when they come back to it. Each read is over before the next one is waited for.
export function useKeepUp(load: () => Promise<void>, seconds: number, on: () => boolean = () => true): void {
  const seen = ref(!document.hidden);
  const look = (): void => void (seen.value = !document.hidden);
  document.addEventListener("visibilitychange", look);
  onScopeDispose(() => document.removeEventListener("visibilitychange", look));

  watch(
    () => seen.value && on(),
    (goes, before, onCleanup) => {
      if (!goes) return;
      let timer = 0;
      let over = false;
      onCleanup(() => {
        over = true;
        window.clearTimeout(timer);
      });
      async function read(): Promise<void> {
        await load();
        wait();
      }
      function wait(): void {
        if (!over) timer = window.setTimeout(() => void read(), seconds * 1000);
      }
      if (before === false) void read();
      else wait(); // the page reads by itself when it is opened
    },
    { immediate: true },
  );
}

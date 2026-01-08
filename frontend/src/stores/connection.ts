// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { onScopeDispose, ref, shallowRef } from "vue";

import { health, onAnswer } from "@/api/http";

// Whether the server answers. Every request tells, in passing. Once one finds nobody there the store asks by itself,
// until somebody is, so that a page can stay as it was and go on by itself.

const SURE_AFTER_MS = 1000; // a request that was lost on the way is no reason to alarm anybody
const ASK_EVERY_MS = 5000;

export const useConnectionStore = defineStore("connection", () => {
  const lost = shallowRef<Date | null>(null); // when the server was heard last, for as long as it is not
  const returns = ref(0); // how often it came back, which is when a page reads again what it shows
  let heard = new Date();
  let timer: number | undefined; // set while there is a doubt

  function ask(): Promise<void> {
    return health().then(
      () => undefined,
      () => undefined, // which has been told already, as of every request
    );
  }

  function told(answers: boolean): void {
    if (answers) {
      heard = new Date();
      window.clearTimeout(timer);
      timer = undefined;
      if (lost.value) returns.value++;
      lost.value = null;
      return;
    }
    if (timer === undefined) wait(SURE_AFTER_MS);
  }

  function wait(ms: number): void {
    timer = window.setTimeout(async () => {
      const last = heard;
      await ask();
      if (heard !== last) return;
      lost.value ??= heard;
      wait(ASK_EVERY_MS);
    }, ms);
  }

  onScopeDispose(onAnswer(told));

  return { lost, returns, ask };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useConnectionStore, import.meta.hot));
}

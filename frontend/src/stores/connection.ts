// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { getCurrentScope, onScopeDispose, ref, shallowRef } from "vue";

import { health, onAnswer } from "@/api/http";

// Whether the server answers. Every request tells, in passing. Once one finds nobody there the store asks by itself,
// until somebody is, so that a page can stay as it was and go on by itself.

const SURE_AFTER_MS = 1000; // a request that was lost on the way is no reason to alarm anybody
const ASK_EVERY_MS = 5000;

export const useConnectionStore = defineStore("connection", () => {
  const scope = getCurrentScope()!;
  const lost = shallowRef<Date | null>(null); // when the server was heard last, for as long as it is not
  const returns = ref(0); // how often it answered again after a request it did not, which a page then makes once more
  const version = ref(""); // of the server, once it was asked
  let heard = new Date();
  let timer: number | undefined; // set while there is a doubt
  let returned = 0; // when it last did
  let pause: number | undefined; // set while that has to wait

  function ask(): Promise<void> {
    return health().then(
      (well) => {
        version.value = well.version;
      },
      () => undefined, // which has been told already, as of every request
    );
  }

  function told(answers: boolean): void {
    if (answers) {
      heard = new Date();
      if (timer === undefined) return;
      window.clearTimeout(timer);
      timer = undefined;
      lost.value = null;
      comeBack();
      return;
    }
    if (timer === undefined) wait(SURE_AFTER_MS);
  }

  // comeBack has pages make their requests once more. Something can keep one of them back for good and let the others
  // through, such as a browser that blocks some addresses. Then this would never end, so there is a while between two.
  function comeBack(): void {
    if (pause !== undefined) return;
    const left = returned + ASK_EVERY_MS - Date.now();
    if (left > 0) {
      pause = window.setTimeout(() => {
        pause = undefined;
        comeBack();
      }, left);
      return;
    }
    returned = Date.now();
    returns.value++;
  }

  function wait(ms: number): void {
    timer = window.setTimeout(async () => {
      const last = heard;
      await ask();
      if (heard !== last || !scope.active) return;
      lost.value ??= heard;
      wait(ASK_EVERY_MS);
    }, ms);
  }

  onScopeDispose(onAnswer(told));
  onScopeDispose(() => {
    window.clearTimeout(timer);
    window.clearTimeout(pause);
  });

  return { lost, returns, version, ask };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useConnectionStore, import.meta.hot));
}

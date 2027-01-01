// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, shallowRef } from "vue";

// What somebody has changed on the page that is open, and not saved. The page says so (AskBeforeLeaving). Whatever takes
// them away from it without going to another page asks here first.

export interface Unsaved {
  is: () => boolean;
  ask: () => Promise<boolean>; // whether they mean to leave it
}

export const useUnsavedStore = defineStore("unsaved", () => {
  const page = shallowRef<Unsaved | null>(null);
  const any = computed(() => page.value?.is() ?? false);

  // keep has a page say so for as long as it is open, and gives back what ends that.
  function keep(one: Unsaved): () => void {
    page.value = one;
    return () => {
      if (page.value === one) page.value = null;
    };
  }

  // mayLeave says whether they may be taken away, and asks them where something would be lost.
  async function mayLeave(): Promise<boolean> {
    return !page.value?.is() || page.value.ask();
  }

  // stays says whether the page has to be left as it is, where nobody is asked: something on it is not saved, or a window is
  // open. That can have something in it too, such as a token, which is shown only once.
  const stays = (): boolean => any.value || document.querySelector("dialog[open]") !== null;

  return { any, keep, mayLeave, stays };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useUnsavedStore, import.meta.hot));
}

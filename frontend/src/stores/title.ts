// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

// What a page calls itself, when that is not known before it has loaded. App.vue makes the tab's title of it.
export const useTitleStore = defineStore("title", () => {
  const own = ref("");

  function setOwn(title: string): void {
    own.value = title;
  }

  return { own, setOwn };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useTitleStore, import.meta.hot));
}

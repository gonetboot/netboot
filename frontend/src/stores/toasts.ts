// SPDX-License-Identifier: Apache-2.0

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

// What is said for a moment at the foot of the page: that something was done, or why it was not. In a store, because
// whoever has something to say is rarely what draws it, and may be gone by the time it is read.

export interface Toast {
  id: number;
  bad: boolean;
  words: string;
  more?: string; // said smaller, beneath
}

const GONE_AFTER_MS = 5000;
const MOST = 3; // that went wrong, or they would cover what somebody needs next

export const useToastsStore = defineStore("toasts", () => {
  const items = ref<Toast[]>([]); // the oldest first
  let next = 1;

  function dismiss(id: number): void {
    items.value = items.value.filter((toast) => toast.id !== id);
  }

  function done(words: string, more?: string): void {
    const id = next++;
    items.value.push({ id, bad: false, words, more });
    window.setTimeout(() => dismiss(id), GONE_AFTER_MS);
  }

  // What went wrong stays until somebody has read it. The same again takes the place of what was there.
  function failed(words: string, more?: string): void {
    const others = items.value.filter((one) => !one.bad || one.words !== words || one.more !== more);
    const old = others.filter(({ bad }) => bad).slice(0, 1 - MOST);
    items.value = [...others.filter((one) => !old.includes(one)), { id: next++, bad: true, words, more }];
  }

  function clear(): void {
    items.value = [];
  }

  return { items, done, failed, dismiss, clear };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useToastsStore, import.meta.hot));
}

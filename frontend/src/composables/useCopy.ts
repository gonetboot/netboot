// SPDX-License-Identifier: Apache-2.0

import { onScopeDispose, ref, type Ref } from "vue";

import { useToastsStore } from "@/stores/toasts";

// useCopy puts words on the clipboard, and says for a moment that they are there.
//
// A boot server is often on a network of its own and spoken to over plain HTTP, where a browser gives a page no clipboard.
// There is an older way, which works there too.
export function useCopy(): { copy: (words: string) => Promise<void>; copied: Readonly<Ref<boolean>> } {
  const toasts = useToastsStore();
  const copied = ref(false);
  let timer: number | undefined;

  async function copy(words: string): Promise<void> {
    if (!(await newWay(words)) && !oldWay(words)) {
      toasts.failed("This browser would not copy it.", "Select it, and copy it by hand.");
      return;
    }
    copied.value = true;
    window.clearTimeout(timer);
    timer = window.setTimeout(() => (copied.value = false), 1500);
  }

  onScopeDispose(() => window.clearTimeout(timer));
  return { copy, copied };
}

async function newWay(words: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(words);
    return true;
  } catch {
    return false; // there is none, or it was not allowed
  }
}

function oldWay(words: string): boolean {
  const area = document.createElement("textarea");
  area.value = words;
  area.readOnly = true;
  area.className = "visually-hidden";
  const back = document.activeElement;
  // While a window is open, nothing outside of it can be selected.
  ([...document.querySelectorAll("dialog[open]")].at(-1) ?? document.body).append(area);
  area.focus({ preventScroll: true });
  area.select();
  try {
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    area.remove();
    if (back instanceof HTMLElement) back.focus();
  }
}

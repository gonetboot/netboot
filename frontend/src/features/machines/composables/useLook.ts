// SPDX-License-Identifier: Apache-2.0

import { ref, watch, type Ref } from "vue";

import { LOOK_STORAGE_KEY } from "@/content/app";
import { useSessionStore } from "@/stores/session";

export type Look = "icons" | "list";

// useLook is how somebody likes to look at the machines. The browser remembers it for each person who signs in with it.
export function useLook(): Ref<Look> {
  const key = `${LOOK_STORAGE_KEY}-${useSessionStore().me?.id}`;
  const look = ref<Look>(stored(key) === "list" ? "list" : "icons");
  watch(look, (now) => remember(key, now));
  return look;
}

function stored(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null; // a private window may not let us look
  }
}

function remember(key: string, look: Look): void {
  try {
    localStorage.setItem(key, look);
  } catch {
    // It holds for this page all the same.
  }
}

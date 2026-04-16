// SPDX-License-Identifier: Apache-2.0

import { ref, watch, type Ref } from "vue";

import { WRAPS_STORAGE_KEY } from "@/content/app";

// useWrapping is whether long lines go on in the next one, which is remembered for the next file.
export function useWrapping(): Ref<boolean> {
  const wraps = ref(false);
  try {
    wraps.value = localStorage.getItem(WRAPS_STORAGE_KEY) === "yes";
  } catch {
    // A private window may not let us look.
  }
  watch(wraps, (now) => {
    try {
      if (now) localStorage.setItem(WRAPS_STORAGE_KEY, "yes");
      else localStorage.removeItem(WRAPS_STORAGE_KEY);
    } catch {
      // It holds for this page all the same.
    }
  });
  return wraps;
}

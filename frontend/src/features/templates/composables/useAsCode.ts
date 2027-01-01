// SPDX-License-Identifier: Apache-2.0

import { ref, watch, type Ref } from "vue";

import { AS_CODE_STORAGE_KEY } from "@/content/app";

// useAsCode is whether somebody wants an answer file (id) as code, which is remembered for each of them: one that somebody
// has written all by themself has little to gain from being cut into its parts.
export function useAsCode(id: number): Ref<boolean> {
  const all = (): string[] => (localStorage.getItem(AS_CODE_STORAGE_KEY) ?? "").split(" ").filter(Boolean);
  const wants = ref(false);
  try {
    wants.value = all().includes(String(id));
  } catch {
    // A private window may not let us look.
  }
  watch(wants, (now) => {
    try {
      const others = all().filter((one) => one !== String(id));
      localStorage.setItem(AS_CODE_STORAGE_KEY, (now ? [...others, String(id)] : others).join(" "));
    } catch {
      // It holds for this page all the same.
    }
  });
  return wants;
}

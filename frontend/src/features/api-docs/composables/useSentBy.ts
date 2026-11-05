// SPDX-License-Identifier: Apache-2.0

import { ref, watch, type Ref } from "vue";

import { SENT_BY_STORAGE_KEY } from "@/content/app";

export type SentBy = "curl" | "ansible";

// useSentBy is what the examples of the API are written for. Whoever writes for Ansible does so the next time too, so the
// browser remembers it.
export function useSentBy(): Ref<SentBy> {
  const sentBy = ref<SentBy>("curl");
  try {
    if (localStorage.getItem(SENT_BY_STORAGE_KEY) === "ansible") sentBy.value = "ansible";
  } catch {
    // A private window may not let us look.
  }
  watch(sentBy, (now) => {
    try {
      localStorage.setItem(SENT_BY_STORAGE_KEY, now);
    } catch {
      // It holds for this page all the same.
    }
  });
  return sentBy;
}

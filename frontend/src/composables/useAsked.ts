// SPDX-License-Identifier: Apache-2.0

import { computed, type WritableComputedRef } from "vue";
import { useRoute, useRouter } from "vue-router";

// useAsked is a word at the end of a page's address: what is looked for, or which of a list are shown. There it is still
// known when the page is read again or gone back to, and it can be sent to somebody.
export function useAsked(name: string): WritableComputedRef<string> {
  const route = useRoute();
  const router = useRouter();
  return computed({
    get: () => {
      const word = route.query[name];
      return typeof word === "string" ? word : "";
    },
    set: (word) => void router.replace({ query: { ...route.query, [name]: word || undefined } }),
  });
}

// SPDX-License-Identifier: Apache-2.0

import { watch } from "vue";
import { useRoute, useRouter } from "vue-router";

import { usePageTitle } from "@/composables/usePageTitle";
import { isPageOfOne, pageOf } from "@/utils/pages";

// useItsName is for a page about one thing, by its number. The tab is named after that, and the address keeps to the name:
// somebody can change it while the page is open, and an address can be older than that. It stays the same page (samePage),
// so nothing on it is lost.
export function useItsName(id: number, name: () => string | undefined, title = (name: string): string => name): void {
  usePageTitle(() => {
    const is = name();
    return is ? title(is) : "";
  });

  const route = useRoute();
  const router = useRouter();
  watch([name, () => route.params.name], ([is, at]) => {
    if (!is || !isPageOfOne(route.name) || route.meta.id !== id) return;
    const to = pageOf(route.name, { id, name: is });
    if (to.params.name !== at) void router.replace({ ...to, query: route.query, hash: route.hash });
  });
}

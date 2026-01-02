// SPDX-License-Identifier: Apache-2.0

import { onBeforeUnmount, toValue, watchEffect, type MaybeRefOrGetter } from "vue";

import { useTitleStore } from "@/stores/title";

// usePageTitle names the tab after what a page shows, such as a machine, for as long as the page is there.
export function usePageTitle(title: MaybeRefOrGetter<string>): void {
  const titles = useTitleStore();
  watchEffect(() => titles.setOwn(toValue(title)));
  onBeforeUnmount(() => titles.setOwn(""));
}

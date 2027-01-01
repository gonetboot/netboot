// SPDX-License-Identifier: Apache-2.0

import { computed, watch, type ComputedRef } from "vue";

import { useLoad } from "@/composables/useLoad";
import { getFree, type Free } from "@/features/networks/api";
import { same } from "@/utils/same";

export interface Wanted extends Free {
  on: number; // which network
}

// useFree is the next addresses that nobody has, so that one can be seen before it is given out: nothing where none is
// wanted, or while it is being asked. It is not kept for anybody. Whoever saves first is given it, and the next one another.
export function useFree(wanted: () => Wanted | undefined): ComputedRef<string[] | undefined> {
  const found = useLoad(async () => {
    const what = wanted();
    if (!what) return undefined;
    const { on, ...free } = what;
    return { what, addresses: await getFree(on, free) };
  });
  watch(
    () => JSON.stringify(wanted()),
    (is) => is && void found.load(),
    { immediate: true },
  );
  return computed(() => {
    const is = found.data.value;
    return is && same(is.what, wanted()) ? is.addresses : undefined;
  });
}

// SPDX-License-Identifier: Apache-2.0

import { computed, ref, watch, type ComputedRef, type Ref } from "vue";

import type { Plan } from "@/features/machines/plan";

// useAskToBoot is for whoever has the window that asks machines to boot what they are set to (AskToBoot): what that would
// do, if anything, and whether it is open. What was asked about one of the two must never become the other under somebody's
// finger, so it closes when they have been set to something else in the meantime.
export function useAskToBoot(plan: () => Plan): {
  does: ComputedRef<"install" | "start" | null>;
  asking: Ref<boolean>;
} {
  const does = computed(() => {
    const { asked, installs } = plan();
    return asked.length ? (installs ? "install" : "start") : null;
  });
  const asking = ref(false);
  watch(does, () => (asking.value = false));
  return { does, asking };
}

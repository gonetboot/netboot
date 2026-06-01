// SPDX-License-Identifier: Apache-2.0

import { computed, onMounted, watch, type ComputedRef, type Ref, type ShallowRef } from "vue";

import { useAction } from "@/composables/useAction";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { addBootloaders, getBootloaders, type Bootloaders } from "@/features/media/api";
import { useStatusStore } from "@/stores/status";
import { useToastsStore } from "@/stores/toasts";

export interface Loaders {
  loaders: ShallowRef<Bootloaders | undefined>;
  coming: ComputedRef<boolean>;
  load: () => Promise<void>;
  get: () => Promise<void>;
  busy: Readonly<Ref<boolean>>;
}

// useLoaders is for a page that shows the bootloaders beside other things. While they are on their way, which takes a few
// seconds, it looks for them all the time, and the menu knows at once when they are here.
export function useLoaders(): Loaders {
  const status = useStatusStore();
  const toasts = useToastsStore();

  const { data: loaders, load } = useLoad(getBootloaders);
  const coming = computed(() => loaders.value?.last?.state === "coming");
  onMounted(load);
  useKeepUp(load, 10, () => !coming.value);
  useKeepUp(load, 1, () => coming.value);
  watch(coming, () => void status.read());

  const { run, busy, error } = useAction(async () => {
    loaders.value = await addBootloaders();
  });
  async function get(): Promise<void> {
    if (!(await run()) && error.value) toasts.failed("The bootloaders could not be got.", error.value);
  }
  return { loaders, coming, load, get, busy };
}

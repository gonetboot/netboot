// SPDX-License-Identifier: Apache-2.0

import { ref, shallowRef, watch, type Ref, type ShallowRef } from "vue";

import { errorMessage, NOT_REACHED } from "@/api/http";
import { useConnectionStore } from "@/stores/connection";

export interface Load<T> {
  data: ShallowRef<T | undefined>; // what was read last, and nothing until something was
  error: Ref<string>; // why the last read failed, in words
  load: () => Promise<void>; // reads, and never throws
}

// useLoad keeps what a page shows. A read that fails leaves what was there. Of several that are under way only the last
// one counts, so an old answer that comes late never takes the place of a newer one. That the server does not answer is
// not said here, because the frame says it on every page, and once it does again the page is read again.
export function useLoad<T>(read: () => Promise<T>): Load<T> {
  const data = shallowRef<T>();
  const error = ref("");
  let last = 0;

  async function load(): Promise<void> {
    const mine = ++last;
    try {
      const got = await read();
      if (mine !== last) return;
      data.value = got;
      error.value = "";
    } catch (e) {
      const why = errorMessage(e);
      if (mine === last && why !== NOT_REACHED) error.value = why;
    }
  }

  const connection = useConnectionStore();
  watch(
    () => connection.returns,
    () => {
      if (last) void load();
    },
  );

  return { data, error, load };
}

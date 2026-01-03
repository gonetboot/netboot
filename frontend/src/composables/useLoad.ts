// SPDX-License-Identifier: Apache-2.0

import { ref, shallowRef, type Ref, type ShallowRef } from "vue";

import { errorMessage } from "@/api/http";

export interface Load<T> {
  data: ShallowRef<T | undefined>; // what was read last, and nothing until something was
  error: Ref<string>; // why the last read failed, in words
  load: () => Promise<void>; // reads, and never throws
}

// useLoad keeps what a page shows. A read that fails leaves what was there. Of several that are under way only the last
// one counts, so an old answer that comes late never takes the place of a newer one.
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
      if (mine === last) error.value = errorMessage(e);
    }
  }

  return { data, error, load };
}

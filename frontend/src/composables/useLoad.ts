// SPDX-License-Identifier: Apache-2.0

import { ref, shallowRef, watch, type Ref, type ShallowRef } from "vue";

import { ApiError, errorMessage, NOT_REACHED } from "@/api/http";
import { useConnectionStore } from "@/stores/connection";

export interface Load<T> {
  data: ShallowRef<T | undefined>; // what was read last, and nothing until something was
  error: Ref<string>; // why the last read failed, in words
  gone: Ref<boolean>; // because there is no such thing, or none any more
  load: () => Promise<void>; // reads, is done once nothing newer is under way, and never throws
}

// useLoad keeps what a page shows. A read that fails leaves what was there. Of several that are under way only the last
// one counts, so an old answer that comes late never takes the place of a newer one. That the server does not answer is
// not said here, because the frame says it on every page, and once it does again the page is read again.
export function useLoad<T>(read: () => Promise<T>): Load<T> {
  const data = shallowRef<T>();
  const error = ref("");
  const gone = ref(false);
  let last = 0;
  let newest: Promise<void> | undefined;

  async function once(mine: number): Promise<void> {
    try {
      const got = await read();
      if (mine !== last) return;
      data.value = got;
      error.value = "";
      gone.value = false;
    } catch (e) {
      const why = errorMessage(e);
      if (mine !== last || why === NOT_REACHED) return;
      error.value = why;
      gone.value = e instanceof ApiError && e.status === 404;
    }
  }

  async function load(): Promise<void> {
    newest = once(++last);
    let waited: number;
    do {
      waited = last;
      await newest;
    } while (waited !== last);
  }

  const connection = useConnectionStore();
  watch(
    () => connection.returns,
    () => {
      if (last) void load();
    },
  );

  return { data, error, gone, load };
}

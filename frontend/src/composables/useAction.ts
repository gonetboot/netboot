// SPDX-License-Identifier: Apache-2.0

import { ref, type Ref } from "vue";

import { ApiError, errorMessage } from "@/api/http";

export interface Action<Args extends unknown[]> {
  run: (...args: Args) => Promise<boolean>; // says whether it worked, and never throws
  busy: Readonly<Ref<boolean>>;
  error: Ref<string>; // why it did not work, in words
  fields: Ref<Readonly<Record<string, string>>>; // what the server found wrong with each field
  clear: () => void; // forgets what went wrong
}

// useAction is for what a press of a button does. While it runs, another press does nothing: whoever presses twice
// does not want two of it.
export function useAction<Args extends unknown[]>(act: (...args: Args) => Promise<unknown>): Action<Args> {
  const busy = ref(false);
  const error = ref("");
  const fields = ref<Readonly<Record<string, string>>>({});

  function clear(): void {
    error.value = "";
    fields.value = {};
  }

  async function run(...args: Args): Promise<boolean> {
    if (busy.value) return false;
    busy.value = true;
    clear();
    try {
      await act(...args);
      return true;
    } catch (e) {
      error.value = errorMessage(e);
      if (e instanceof ApiError) fields.value = e.fields;
      return false;
    } finally {
      busy.value = false;
    }
  }

  return { run, busy, error, fields, clear };
}

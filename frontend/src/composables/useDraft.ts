// SPDX-License-Identifier: Apache-2.0

import { computed, ref, shallowRef, watch, type ComputedRef, type Ref } from "vue";

import { useAction } from "@/composables/useAction";
import { same } from "@/utils/same";

export interface Draft<T extends object> {
  draft: Ref<T>; // what the fields show
  changed: ComputedRef<number>; // how many of them are not as they are saved
  changes: () => Partial<T>; // those, as they would be sent
  undo: () => void;
  save: () => Promise<boolean>; // says whether it worked, and never throws
  saving: Readonly<Ref<boolean>>;
  error: Ref<string>; // why it did not work, in words
  fields: Ref<Readonly<Record<string, string>>>; // what the server found wrong with each field
}

// useDraft keeps what somebody changes on a page until they save it. What is saved can change meanwhile, by somebody else
// or by another button of the page: a field that was left alone follows it, and one that was written in stays as it is.
//
// send is given only what differs. It answers with what is saved then, which is not always what was sent: a name loses the
// spaces around it.
export function useDraft<T extends object>(saved: () => T, send: (changes: Partial<T>) => Promise<T>): Draft<T> {
  const base = shallowRef(copy(saved()));
  const draft = ref(copy(saved())) as Ref<T>;
  const keys = Object.keys(base.value) as (keyof T)[];
  const differing = computed(() => keys.filter((key) => !same(draft.value[key], base.value[key])));

  // take has another state count as the saved one. What was sent to get there is no change any more.
  function take(now: T, sent: Partial<T> = {}): void {
    for (const key of keys) {
      const written = draft.value[key];
      if (same(written, base.value[key]) || (key in sent && same(written, sent[key])))
        draft.value[key] = copy(now[key]);
    }
    base.value = copy(now);
  }
  watch(saved, (now) => take(now));

  function changes(): Partial<T> {
    const differ: Partial<T> = {};
    for (const key of differing.value) differ[key] = copy(draft.value[key]);
    return differ;
  }

  const { run, busy, error, fields, clear } = useAction(async () => {
    const sent = changes();
    take(await send(sent), sent);
  });

  function undo(): void {
    clear();
    draft.value = copy(base.value);
  }

  const changed = computed(() => differing.value.length);
  return { draft, changed, changes, undo, save: run, saving: busy, error, fields };
}

// What is saved is what the server sends, so JSON holds all of it.
const copy = <V>(value: V): V => JSON.parse(JSON.stringify(value)) as V;

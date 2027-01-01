// SPDX-License-Identifier: Apache-2.0

import { computed, ref, shallowRef, watch, type ComputedRef, type Ref } from "vue";

import { useAction } from "@/composables/useAction";
import { mergeField, type Merge } from "@/utils/merge";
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

// Several is for a page with a field that holds several things, such as variables. To the server that is one thing, and what
// is sent takes the place of all that is there. So what is saved now is read right before that, and nobody undoes what
// somebody else has saved since the page was read.
export interface Several<T extends object> {
  read: () => Promise<T>;
  merge?: { [K in keyof T]?: Merge<T[K]> }; // for fields that are neither one thing nor names with what each is
}

// useDraft keeps what somebody changes on a page until they save it. What is saved can change meanwhile, by somebody else
// or by another button of the page: what was left alone follows it, and what was changed here stays as it is.
//
// send is given only what differs, and from what. It answers with what is saved then, which is not always what was sent: a
// name loses the spaces around it.
export function useDraft<T extends object>(
  saved: () => T,
  send: (changes: Partial<T>, was: T) => Promise<T>,
  several?: Several<T>,
): Draft<T> {
  const base = shallowRef(copy(saved()));
  const draft = ref(copy(base.value)) as Ref<T>;
  const keys = Object.keys(base.value) as (keyof T)[];
  const differing = computed(() => keys.filter((key) => !same(draft.value[key], base.value[key])));

  // take has another state count as the saved one. What was sent to get there is no change any more.
  function take(now: T, sent: Partial<T> = {}): void {
    const was = { ...base.value, ...sent };
    const next = { ...now };
    for (const key of keys) {
      const merge: Merge<T[typeof key]> = several?.merge?.[key] ?? mergeField;
      next[key] = merge(was[key], was[key], now[key]); // as this page knows it, which may tell things apart in its own way
      const written = merge(was[key], draft.value[key], next[key]);
      if (!same(written, draft.value[key])) draft.value[key] = copy(written);
    }
    base.value = copy(next);
  }
  watch(saved, (now) => take(now));

  function changes(): Partial<T> {
    const differ: Partial<T> = {};
    for (const key of differing.value) differ[key] = copy(draft.value[key]);
    return differ;
  }

  const { run, busy, error, fields, clear } = useAction(async () => {
    if (several) take(await several.read());
    if (!differing.value.length) return; // somebody else has done the same
    const sent = changes();
    take(await send(sent, base.value), sent);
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

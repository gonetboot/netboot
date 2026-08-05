// SPDX-License-Identifier: Apache-2.0

import { computed, nextTick, shallowRef, type ComputedRef, type Ref, type WritableComputedRef } from "vue";

import { useAction } from "@/composables/useAction";
import { useDraft, type Draft } from "@/composables/useDraft";
import { askAll, changeWay, getWay, tryWay, type AnyWay, type Somebody, type Tried } from "@/features/ways/api";
import { mergeRoles } from "@/features/ways/roles";

// Trial is a way being tried out with what is on its page, saved or not. Nothing comes of it but what it says.
export interface Trial {
  run: (somebody?: Somebody) => Promise<void>;
  busy: Readonly<Ref<boolean>>;
  error: Ref<string>; // why it could not even be tried, where no field says it
  shows: ComputedRef<Shown | null>;
}
export type Shown = Tried & { old: boolean }; // of what was on the page before

export interface Page<W extends AnyWay> {
  way: () => W;
  changed: () => void; // it has to be read again
  toWrong: () => boolean; // goes to the first field that was refused, if there is one
}

export interface UseWay<W extends AnyWay> {
  form: Draft<W["settings"]>;
  on: WritableComputedRef<boolean>;
  trial: Trial;
}

// useWay is what the page of a way to sign in goes by: the draft of what is set, the switch in it, and a trial with that.
export function useWay<W extends AnyWay>(page: Page<W>): UseWay<W> {
  type Settings = W["settings"];
  const { kind } = page.way(); // which is another page for another one
  const enabled = `${kind}_enabled` as keyof Settings;

  const last = shallowRef<{ tried: Tried; with: string } | null>(null);
  const written = computed(() => JSON.stringify(form.draft.value));

  // One that is saved for the first time is meant to be used.
  const form = useDraft<Settings>(
    () => page.way().settings,
    async (changes) => {
      const { set_up, fixed } = page.way();
      const isFixed = (fixed as Partial<Record<keyof Settings, string>>)[enabled];
      const now = await changeWay(kind, set_up || isFixed ? changes : { ...changes, [enabled]: "true" });
      last.value = null; // what is saved is asked about by the server
      page.changed();
      return now.settings as Settings;
    },
    {
      read: async () => (await getWay(kind)).settings as Settings,
      merge: { [`${kind}_group_roles`]: mergeRoles } as object,
    },
  );

  const on = computed({
    get: () => form.draft.value[enabled] === "true",
    set: (is) => (form.draft.value[enabled] = String(is) as Settings[keyof Settings]),
  });

  const { run, busy, error, fields } = useAction(async (somebody?: Somebody) => {
    const goesBy = written.value;
    last.value = { tried: await tryWay(kind, form.changes(), somebody), with: goesBy };
    // A way that did not work and does now has only not been asked since.
    if (last.value.tried.good && !form.changed.value && page.way().health.state === "failing") {
      await askAll();
      page.changed();
    }
  });

  async function tryIt(somebody?: Somebody): Promise<void> {
    if (busy.value) return;
    form.fields.value = {};
    if (await run(somebody)) return;
    last.value = null;
    form.fields.value = fields.value;
    await nextTick();
    if (page.toWrong()) error.value = "";
  }

  // Until somebody tries it, one that does not work shows how far the server comes with it.
  const shows = computed((): Shown | null => {
    if (last.value) return { ...last.value.tried, old: last.value.with !== written.value };
    const { state, steps, says } = page.way().health;
    return state === "failing" ? { steps, says, good: false, old: form.changed.value > 0 } : null;
  });

  return { form, on, trial: { run: tryIt, busy, error, shows } };
}

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, useTemplateRef } from "vue";

import BaseNote from "@/components/BaseNote.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { changeFile, getStarters, getStarterText, putBack, type Starter } from "@/features/templates/api";
import StarterRow from "@/features/templates/components/StarterRow.vue";
import { useToastsStore } from "@/stores/toasts";
import { some } from "@/utils/words";

// The files that Netboot comes with: to put back those that somebody has deleted, and to have one again as it came.
const emit = defineEmits<{ close: []; changed: [] }>();

const toasts = useToastsStore();
const view = useTemplateRef("view");

const starters = useLoad(getStarters);
onMounted(starters.load);

const { run, busy, error } = useAction(async (act: () => Promise<unknown>, said: string) => {
  await act();
  await starters.load();
  toasts.done(said);
  emit("changed");
  view.value?.focus(); // the button that was pressed is gone
});
const replace = ({ id, name, format }: Starter): Promise<boolean> =>
  run(
    async () => changeFile("template", id!, { body: await getStarterText(name), format }),
    "It is the starter file again.",
  );
const back = (gone: Starter[]): Promise<boolean> =>
  run(
    () => putBack(gone.map(({ name }) => name)),
    gone.length === 1 ? `${gone[0]!.name} is here again.` : "They are here again.",
  );

const inState = (state: Starter["state"]): Starter[] =>
  (starters.data.value?.snippets ?? []).filter((snippet) => snippet.state === state);
const gone = computed(() => inState("gone"));
const pieces = computed(() => {
  const all = starters.data.value?.snippets.length;
  if (gone.value.length)
    return `${gone.value.length} of their ${all} snippets ${gone.value.length === 1 ? "is" : "are"} gone.`;
  const own = inState("kept_out").map(({ name }) => name);
  if (own.length) return `Their ${all} snippets are here too, but yours in place of ${some(own)}.`;
  return `Their ${all} snippets are here too.`;
});
</script>

<template>
  <!-- It opens once there is something to read, or it would grow under the eyes of whoever opened it. -->
  <BaseWindow
    v-if="starters.data.value || starters.error.value"
    ref="view"
    class="nb-window-xl"
    title="Starter files"
    lead="One for each installer, onto one disk, using the whole of it. A new version of Netboot updates the ones nobody has changed, and leaves yours alone."
    :stay="busy"
    @close="emit('close')"
  >
    <BaseNote v-if="error || starters.error.value" tone="danger" role="alert">
      {{ error || starters.error.value }}
    </BaseNote>
    <ul class="nb-rows nb-rows-tight">
      <StarterRow
        v-for="starter in starters.data.value?.templates"
        :key="starter.name"
        :starter="starter"
        :busy="busy"
        @replace="replace(starter)"
        @back="back([starter])"
      />
    </ul>
    <template #foot>
      <p v-if="starters.data.value">
        {{ pieces }}
        <button v-if="gone.length" type="button" class="nb-link" :disabled="busy" @click="back(gone)">
          Put {{ gone.length === 1 ? "it" : "them" }} back
        </button>
      </p>
      <button type="button" class="btn btn-primary" :disabled="busy" @click="emit('close')">Close</button>
    </template>
  </BaseWindow>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts" generic="T extends object">
import { computed, nextTick, useTemplateRef } from "vue";

import AskBeforeLeaving from "@/components/AskBeforeLeaving.vue";
import SaveBar from "@/components/SaveBar.vue";
import type { Draft } from "@/composables/useDraft";
import { useToastsStore } from "@/stores/toasts";
import { count } from "@/utils/words";

// A page whose fields are saved together (useDraft). A bar comes up with the first change, counts them, and stays in sight
// until they are saved or undone. Whoever leaves before that is asked whether they mean to.
//
// Windows of the page go beside it and not into it: they have forms of their own.
const props = defineProps<{
  of: Draft<T>;
  what: string; // as in "You changed web-01"
  first?: () => Promise<boolean>; // asks something before it is saved, and says whether to go on
}>();
const changed = computed(() => props.of.changed.value);
const things = computed(() => count(changed.value, "thing"));

const toasts = useToastsStore();
const form = useTemplateRef<HTMLFormElement>("form");

// toWrong goes to the first field that was refused, and says whether there is one to go to.
function toWrong(): boolean {
  // A page also marks what is still missing, which is not why it was refused.
  const refused = Object.keys(props.of.fields.value).length > 0;
  const wrong = refused && form.value?.querySelector<HTMLElement>("[aria-invalid=true]");
  if (wrong) wrong.focus();
  return !!wrong;
}
defineExpose({ toWrong });

async function save(): Promise<void> {
  if (!changed.value || props.of.saving.value) return;
  if (props.first && !(await props.first())) return;
  if (await props.of.save()) {
    toasts.done("Saved.");
    return;
  }
  await nextTick();
  if (!toWrong()) toasts.failed("It is not saved.", props.of.error.value);
}
</script>

<template>
  <form ref="form" class="nb-draft" novalidate @submit.prevent="save">
    <slot />
    <SaveBar v-if="changed" :busy="of.saving.value" @undo="of.undo()">You changed {{ things }}</SaveBar>
  </form>
  <AskBeforeLeaving
    :unsaved="changed > 0"
    :will="[
      {
        icon: 'x-lg',
        what: changed === 1 ? 'What you changed is lost' : `The ${things} you changed are lost`,
        bad: true,
      },
      { icon: 'check-lg', what: 'What was saved stays', more: 'Nothing else changes.' },
    ]"
  >
    <template #picture><slot name="picture" /></template>
    You changed {{ what }}, and that is not saved.
  </AskBeforeLeaving>
</template>

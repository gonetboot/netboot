<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts" generic="T extends object">
import { computed, nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from "vue";
import { useRouter } from "vue-router";

import AskWindow from "@/components/AskWindow.vue";
import type { Draft } from "@/composables/useDraft";
import { useSessionStore } from "@/stores/session";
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

// The bar goes with the last change, and would take the keyboard along. This runs just before it is drawn without it.
watch(changed, (left) => {
  if (!left && document.activeElement?.closest(".nb-save"))
    document.getElementById("main")?.focus({ preventScroll: true });
});

// ---- leaving

const router = useRouter();
const session = useSessionStore();
const answer = shallowRef<((leaves: boolean) => void) | null>(null);

// It is asked by the router and not by the route, which is only asked when another one takes over: from one machine to
// another it is the same route.
const stopAsking = router.beforeEach((to, from) => {
  if (!changed.value || to.path === from.path || !session.me) return true;
  return new Promise<boolean>((resolve) => (answer.value = resolve));
});
function leave(leaves: boolean): void {
  answer.value?.(leaves);
  answer.value = null;
}

// Closing the tab is asked about by the browser itself, in its own words.
function closing(event: BeforeUnloadEvent): void {
  if (changed.value) event.preventDefault();
}
onMounted(() => window.addEventListener("beforeunload", closing));
onBeforeUnmount(() => {
  window.removeEventListener("beforeunload", closing);
  stopAsking();
});
</script>

<template>
  <form ref="form" class="nb-draft" novalidate @submit.prevent="save">
    <slot />
    <div v-if="changed" class="nb-save">
      <div role="region" aria-label="Changes">
        <p>You changed {{ things }}</p>
        <button type="button" class="btn btn-soft" :disabled="of.saving.value" @click="of.undo()">Undo</button>
        <!-- Not disabled meanwhile: a browser takes the keyboard away from a button that is. -->
        <button type="submit" class="btn btn-primary">Save</button>
      </div>
    </div>
  </form>
  <AskWindow
    v-if="answer"
    title="Leave without saving?"
    act="Leave"
    danger
    :will="[
      {
        icon: 'x-lg',
        what: changed === 1 ? 'What you changed is lost' : `The ${things} you changed are lost`,
        bad: true,
      },
      { icon: 'check-lg', what: 'What was saved stays', more: 'Nothing else changes.' },
    ]"
    @act="leave(true)"
    @close="leave(false)"
  >
    <template #picture><slot name="picture" /></template>
    You changed {{ what }}, and that is not saved.
  </AskWindow>
</template>

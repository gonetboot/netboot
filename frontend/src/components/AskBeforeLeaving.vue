<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef } from "vue";
import { useRouter } from "vue-router";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import { useSessionStore } from "@/stores/session";
import { useUnsavedStore } from "@/stores/unsaved";

// Asks whoever leaves a page while something on it is not saved (unsaved) whether they mean to. What that is goes into the
// slot, and the picture of the page into another.
const props = defineProps<{ unsaved: boolean; will: Change[] }>();

const router = useRouter();
const session = useSessionStore();
const answer = shallowRef<((leaves: boolean) => void) | null>(null);
const ask = (): Promise<boolean> => new Promise((resolve) => (answer.value = resolve));

// It is asked by the router and not by the route, which is only asked when another one takes over: from one machine to
// another it is the same route.
const stopAsking = router.beforeEach((to, from) => {
  if (!props.unsaved || to.path === from.path || !session.me) return true;
  return ask();
});
const stopKeeping = useUnsavedStore().keep({ is: () => props.unsaved, ask });
function leave(leaves: boolean): void {
  answer.value?.(leaves);
  answer.value = null;
}

// Closing the tab is asked about by the browser itself, in its own words.
function closing(event: BeforeUnloadEvent): void {
  if (props.unsaved) event.preventDefault();
}
onMounted(() => window.addEventListener("beforeunload", closing));
onBeforeUnmount(() => {
  window.removeEventListener("beforeunload", closing);
  stopAsking();
  stopKeeping();
});
</script>

<template>
  <AskWindow
    v-if="answer"
    title="Leave without saving?"
    act="Leave"
    danger
    :will="will"
    @act="leave(true)"
    @close="leave(false)"
  >
    <template #picture><slot name="picture" /></template>
    <slot />
  </AskWindow>
</template>

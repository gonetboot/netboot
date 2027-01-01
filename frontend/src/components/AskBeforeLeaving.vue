<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onBeforeUnmount, onMounted, shallowRef } from "vue";
import { useRouter } from "vue-router";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import { useSessionStore } from "@/stores/session";
import { useUnsavedStore } from "@/stores/unsaved";
import { samePage } from "@/utils/pages";

// Asks whoever leaves a page while something on it is not saved (unsaved) whether they mean to. What that is goes into the
// slot, and the picture of the page into another.
const props = defineProps<{ unsaved: boolean; will: Change[] }>();

const router = useRouter();
const session = useSessionStore();
const answer = shallowRef<((leaves: boolean) => void) | null>(null);
const ask = (): Promise<boolean> => new Promise((resolve) => (answer.value = resolve));

// It is asked by the router and not by the route, which is only asked when another one takes over: from one machine to
// another it is the same route.
let leaves = false; // they have said so, and the router is on its way
const stopAsking = router.beforeEach(async (to, from) => {
  if (!props.unsaved || samePage(to, from) || !session.me) return true;
  return (leaves = await ask());
});
const stopWaiting = router.afterEach(() => void (leaves = false));
const stopKeeping = useUnsavedStore().keep({ is: () => props.unsaved, ask });
function say(leaves: boolean): void {
  answer.value?.(leaves);
  answer.value = null;
}

// Closing the tab is asked about by the browser itself, in its own words. The router can have it load the page that they
// go to (router/scripts.ts), and they are not asked twice about that.
function closing(event: BeforeUnloadEvent): void {
  if (props.unsaved && !leaves) event.preventDefault();
  leaves = false;
}
onMounted(() => window.addEventListener("beforeunload", closing));
onBeforeUnmount(() => {
  window.removeEventListener("beforeunload", closing);
  stopAsking();
  stopWaiting();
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
    @act="say(true)"
    @close="say(false)"
  >
    <template #picture><slot name="picture" /></template>
    <slot />
  </AskWindow>
</template>

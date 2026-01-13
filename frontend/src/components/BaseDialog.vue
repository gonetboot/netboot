<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onBeforeUnmount, onMounted, useTemplateRef } from "vue";

// What every window over the page is made with, open for as long as it is drawn. It is the browser's own <dialog>: that
// keeps the keyboard in it, lets nobody press what is behind, and gives the keyboard back to where it was. Escape and a
// press beside it ask for it to be closed, unless it is to stay. That is for whoever drew it to do, and to put off while
// something is going on.
//
// It begins at the element that has autofocus, and at itself where none has.
const props = defineProps<{ labelledby: string; stay?: boolean }>();
const emit = defineEmits<{ close: [] }>();

const dialog = useTemplateRef<HTMLDialogElement>("dialog");

onMounted(() => {
  dialog.value?.showModal();
  if (!dialog.value?.querySelector("[autofocus]")) dialog.value?.focus();
});
onBeforeUnmount(() => dialog.value?.close());

defineExpose({ focus: () => dialog.value?.focus() });

// Whoever drags over words to select them may let go beside the window. Only a press that also began there is one.
let beganBeside = false;
function press(event: MouseEvent): void {
  beganBeside = event.target === dialog.value;
}
function release(event: MouseEvent): void {
  if (beganBeside && event.target === dialog.value) leave();
}
function leave(): void {
  if (!props.stay) emit("close");
}

// A browser closes it by itself when Escape is pressed again and again, whatever is said to that. One that is to stay
// comes back.
function closed(): void {
  if (props.stay) dialog.value?.showModal();
  else emit("close");
}
</script>

<template>
  <dialog
    ref="dialog"
    class="nb-window"
    tabindex="-1"
    :aria-labelledby="labelledby"
    @cancel.prevent="leave"
    @close="closed"
    @mousedown="press"
    @click="release"
  >
    <slot />
  </dialog>
</template>

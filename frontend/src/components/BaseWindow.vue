<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onBeforeUnmount, onMounted, useId, useTemplateRef } from "vue";

// A window over the page, open for as long as it is drawn. It is the browser's own <dialog>: that keeps the keyboard in it,
// lets nobody press what is behind, and gives the keyboard back to where it was. The cross, Escape and a press beside it
// ask for it to be closed. That is for whoever drew it to do, and to put off while something is going on.
//
// It begins at the element that has autofocus, and at itself where none has.
defineProps<{ title: string; lead?: string }>();
const emit = defineEmits<{ close: [] }>();

const titleId = useId();
const dialog = useTemplateRef<HTMLDialogElement>("dialog");

onMounted(() => {
  dialog.value?.showModal();
  if (!dialog.value?.querySelector("[autofocus]")) dialog.value?.focus();
});
onBeforeUnmount(() => dialog.value?.close());

// Whoever drags over words to select them may let go beside the window. Only a press that also began there is one.
let beganBeside = false;
function press(event: MouseEvent): void {
  beganBeside = event.target === dialog.value;
}
function release(event: MouseEvent): void {
  if (beganBeside && event.target === dialog.value) emit("close");
}
</script>

<template>
  <dialog
    ref="dialog"
    class="nb-window"
    tabindex="-1"
    :aria-labelledby="titleId"
    @cancel.prevent="emit('close')"
    @close="emit('close')"
    @mousedown="press"
    @click="release"
  >
    <div class="nb-window-in">
      <header>
        <div>
          <h2 :id="titleId">{{ title }}</h2>
          <p v-if="lead">{{ lead }}</p>
        </div>
        <button type="button" class="nb-close" aria-label="Close" @click="emit('close')">
          <i class="bi bi-x-lg" aria-hidden="true"></i>
        </button>
      </header>
      <slot />
      <footer v-if="$slots.foot"><slot name="foot" /></footer>
    </div>
  </dialog>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onBeforeUnmount, useTemplateRef } from "vue";

// The bar that is there for as long as something on a page is not saved. What that is goes into the slot. In a form its
// button sends that.
defineProps<{ busy: boolean }>();
const emit = defineEmits<{ undo: []; save: [] }>();

// It goes with the last change, and would take the keyboard along.
const bar = useTemplateRef("bar");
onBeforeUnmount(() => {
  if (bar.value?.contains(document.activeElement)) document.getElementById("main")?.focus({ preventScroll: true });
});
</script>

<template>
  <div ref="bar" class="nb-save">
    <div role="region" aria-label="Changes">
      <p><slot /></p>
      <button type="button" class="btn btn-soft" :disabled="busy" @click="emit('undo')">Undo</button>
      <!-- Not disabled meanwhile: a browser takes the keyboard away from a button that is. -->
      <button type="submit" class="btn btn-primary" @click="emit('save')">Save</button>
    </div>
  </div>
</template>

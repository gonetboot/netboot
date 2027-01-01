<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onScopeDispose, ref, watch } from "vue";

// A field that looks for something while it is written in: whenever whoever writes pauses, and at once at Enter.
defineProps<{ label: string; placeholder: string }>();
const words = defineModel<string>({ required: true });

const PAUSE_MS = 250;
const written = ref(words.value);
let timer = 0;

function look(): void {
  window.clearTimeout(timer);
  words.value = written.value.trim();
}
function wait(): void {
  window.clearTimeout(timer);
  timer = window.setTimeout(look, PAUSE_MS);
}
onScopeDispose(() => window.clearTimeout(timer));

// They can be changed from elsewhere too, as by going back.
watch(words, (now) => {
  if (now !== written.value.trim()) written.value = now;
});
</script>

<template>
  <div class="nb-find">
    <i class="bi bi-search" aria-hidden="true"></i>
    <input
      v-model="written"
      type="search"
      :aria-label="label"
      :placeholder="placeholder"
      autocomplete="off"
      autocapitalize="none"
      spellcheck="false"
      @input="wait"
      @keydown.enter.prevent="look"
    />
  </div>
</template>

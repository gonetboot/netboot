<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import type { Lines } from "@/features/templates/api";

// Some lines of a file as they are, for what has no fields: to be written in here too.
const props = defineProps<{ text: string; lines: Lines; label: string }>();
const emit = defineEmits<{ write: [lines: Lines, words: string] }>();

// While somebody writes in it, these stay the lines that are meant, whatever is in them.
const held = ref<Lines>();
const at = computed(() => held.value ?? props.lines);
const words = computed(() =>
  props.text
    .split("\n")
    .slice(at.value.from - 1, at.value.to)
    .join("\n"),
);
function write(event: Event): void {
  const now = (event.target as HTMLTextAreaElement).value;
  const { from } = at.value;
  emit("write", at.value, now);
  held.value = { from, to: from + now.split("\n").length - 1 };
}
</script>

<template>
  <textarea
    class="form-control nb-mono"
    :aria-label="label"
    :rows="words.split('\n').length"
    :value="words"
    wrap="off"
    autocapitalize="none"
    spellcheck="false"
    @focus="held = lines"
    @blur="held = undefined"
    @input="write"
  ></textarea>
</template>

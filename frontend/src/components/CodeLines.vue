<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { SnippetFormat } from "@/content/formats";
import { paint } from "@/utils/paint";

// A script or a file to read, with its lines counted. It scrolls sideways, and by the keyboard too, or goes on in the next
// line where it is to be read as a whole. Without a format it is painted as a script.
const props = defineProps<{ text: string; label: string; format?: SnippetFormat; wrap?: boolean }>();
const lines = computed(() => paint(props.text.replace(/\n$/, ""), props.format));
</script>

<template>
  <div class="nb-code" :class="{ 'nb-code-wrap': wrap }" tabindex="0" role="region" :aria-label="label">
    <ol>
      <li v-for="(line, i) in lines" :key="i">
        <span v-for="(piece, j) in line" :key="j" :class="`nb-code-${piece.kind}`">{{ piece.words }}</span>
      </li>
    </ol>
  </div>
</template>

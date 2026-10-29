<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { asking, type Asked } from "@/features/templates/asked";
import type { SentPiece } from "@/features/templates/sent";

// A line that a machine is sent. What was filled in can be pressed, and says where it comes from. That is no <button>,
// because one of those is a single box, and a command as long as a page has to break into lines like the text round it.
defineProps<{ pieces: SentPiece[] }>();
const emit = defineEmits<{ ask: [about: Asked] }>();

function ask(event: Event, { by }: SentPiece): void {
  const { snippet, names } = by!;
  emit("ask", asking(event, snippet || names[0]!, { snippet: !!snippet, with: snippet ? [] : names.slice(1) }));
}
const isKnown = ({ by }: SentPiece): boolean => !!by && !!(by.snippet || by.names.length);
</script>

<template>
  <span
    ><template v-for="(piece, i) in pieces" :key="i"
      ><span
        v-if="isKnown(piece)"
        class="nb-got"
        :class="{ 'nb-got-snippet': piece.by!.snippet }"
        role="button"
        :tabindex="piece.goesOn ? -1 : 0"
        @click.stop="ask($event, piece)"
        @keydown.enter.prevent="ask($event, piece)"
        @keydown.space.prevent="ask($event, piece)"
        >{{ piece.words }}</span
      ><span v-else :class="`nb-code-${piece.kind}`">{{ piece.words }}</span></template
    ></span
  >
</template>

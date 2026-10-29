<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Piece } from "@/features/templates/disk";

// What a disk is cut into, drawn from what the file says.
const props = defineProps<{ pieces: Piece[] }>();
const words = computed(() => `The disk: ${props.pieces.map(({ name, says }) => `${name}, ${says}`).join("; ")}.`);
</script>

<template>
  <div class="nb-cake" role="img" :aria-label="words">
    <div v-for="piece in pieces" :key="piece.kind" :class="`nb-cake-${piece.kind}`" :style="{ flexGrow: piece.wide }">
      <b>{{ piece.name }}</b><span>{{ piece.says }}</span>
    </div>
  </div>
</template>

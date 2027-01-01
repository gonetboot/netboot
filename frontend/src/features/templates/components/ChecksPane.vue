<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseNote from "@/components/BaseNote.vue";
import type { Problem } from "@/features/templates/api";

// What is wrong with a snippet, each with the line that it is on.
defineProps<{ problems?: Problem[]; error: string }>(); // nothing until somebody has looked
const emit = defineEmits<{ goTo: [line: number, keyboard: boolean] }>();
</script>

<template>
  <BaseNote v-if="error" tone="danger" role="alert">{{ error }}</BaseNote>
  <ul v-else class="nb-items">
    <li v-for="(problem, i) in problems" :key="i">
      <span class="nb-disc" :class="problem.stops ? 'nb-disc-bad' : 'nb-disc-warn'" aria-hidden="true">
        <i class="bi bi-exclamation-lg"></i>
      </span>
      <div class="nb-item-words">
        <b>{{ problem.title }}</b>
        <small>{{ problem.more }}</small>
      </div>
      <button
        v-if="problem.line"
        type="button"
        class="nb-to-line"
        @click="emit('goTo', problem.line, $event.detail === 0)"
      >
        Line {{ problem.line }}
      </button>
    </li>
  </ul>
</template>

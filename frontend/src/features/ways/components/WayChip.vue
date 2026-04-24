<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseChip from "@/components/BaseChip.vue";
import type { Health } from "@/features/ways/api";

// How a way does, in a word.
defineProps<{ health: Health; large?: boolean }>();

const CHIPS: Record<Health["state"], { word: string; tone?: "success" | "danger" }> = {
  off: { word: "Off" },
  waiting: { word: "Asking…" },
  working: { word: "Working", tone: "success" },
  failing: { word: "Not working", tone: "danger" },
};
</script>

<template>
  <BaseChip :tone="CHIPS[health.state].tone" :icon="large && health.state === 'working' ? 'check-lg' : undefined">{{
    CHIPS[health.state].word
  }}</BaseChip>
</template>

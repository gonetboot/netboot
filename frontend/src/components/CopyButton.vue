<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useCopy } from "@/composables/useCopy";

// Copies something, and says for a moment that it has.
defineProps<{ value: string }>();
const { copy, copied } = useCopy();
</script>

<template>
  <button type="button" class="btn btn-soft btn-round" aria-label="Copy" title="Copy" @click="copy(value)">
    <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
  </button>
  <span class="visually-hidden" role="status">{{ copied ? "Copied." : "" }}</span>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// How much of a system has come. It stays empty while nobody knows how much there will be.
defineProps<{ name: string; percent?: number }>();
</script>

<template>
  <div
    class="progress"
    role="progressbar"
    :aria-label="name"
    :aria-valuenow="percent"
    aria-valuemin="0"
    aria-valuemax="100"
  >
    <div class="progress-bar" :style="{ '--nb-percent': percent ?? 0 }"></div>
  </div>
</template>

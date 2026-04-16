<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
export interface Segment<T> {
  value: T;
  name: string;
  icon?: string;
  count?: number; // of what somebody has to look at there
}
</script>

<script setup lang="ts" generic="T extends string">
// Ways to look at the same thing, of which one is on.
defineProps<{ label: string; segments: Segment<T>[] }>();
const value = defineModel<T>({ required: true });
</script>

<template>
  <div class="nb-segments" role="group" :aria-label="label">
    <button
      v-for="one in segments"
      :key="one.value"
      type="button"
      :aria-pressed="value === one.value"
      @click="value = one.value"
    >
      <i v-if="one.icon" class="bi" :class="`bi-${one.icon}`" aria-hidden="true"></i>{{ one.name }}
      <span v-if="one.count" class="nb-count">{{ one.count.toLocaleString("en-US") }}</span>
    </button>
  </div>
</template>

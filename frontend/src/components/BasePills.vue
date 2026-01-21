<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
import type { RouteLocationRaw } from "vue-router";

export interface Pill {
  to: RouteLocationRaw;
  name: string;
  count?: number;
  on: boolean;
}
</script>

<script setup lang="ts">
// Which of a list are shown. Each is an address, so that it can be gone back to and sent to somebody.
defineProps<{ label: string; pills: Pill[] }>();
</script>

<template>
  <nav class="nb-pills" :aria-label="label">
    <RouterLink v-for="pill in pills" :key="pill.name" :to="pill.to" :aria-current="pill.on ? 'true' : undefined">
      <b v-if="pill.count">{{ pill.count.toLocaleString("en-US") }}</b>{{ pill.name }}
    </RouterLink>
  </nav>
</template>

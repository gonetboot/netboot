<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseSquare from "@/components/BaseSquare.vue";
import type { Part } from "@/content/menu";

defineProps<{ part: Part; here?: boolean; count?: number }>();
</script>

<template>
  <RouterLink
    :to="{ name: part.to }"
    :title="part.name"
    :class="{ active: here }"
    :aria-current="here ? 'page' : undefined"
  >
    <BaseSquare :icon="part.icon" :colour="part.colour" />
    <span>{{ part.name }}</span>
    <small v-if="count">{{ count.toLocaleString("en-US") }}</small>
  </RouterLink>
</template>

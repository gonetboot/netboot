<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseMark from "@/components/BaseMark.vue";
import BasePicture from "@/components/BasePicture.vue";
import type { Way } from "@/features/ways/api";
import { WAYS } from "@/features/ways/words";

// A way to sign in: in its colour while it is on or being set up (lit), and marked while it does not work.
defineProps<{ way: Way; lit?: boolean; size?: "lg" | "xl" }>();
</script>

<template>
  <BasePicture :icon="WAYS[way.kind].icon" :colour="lit || way.on ? WAYS[way.kind].colour : undefined" :size="size">
    <BaseMark v-if="way.health.state === 'failing'" icon="exclamation-lg" tone="danger" />
  </BasePicture>
</template>

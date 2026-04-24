<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BasePicture from "@/components/BasePicture.vue";

// What there is to see where there is nothing: an icon, what is missing, a sentence about it, and what can be done. Something
// that is only waiting to be set up has its colour already.
defineProps<{ icon: string; colour?: string; title: string; level?: "h1" | "h2"; size?: "lg" | "xl" }>();
</script>

<template>
  <div class="nb-nothing">
    <BasePicture :icon="icon" :colour="colour" :none="!colour" :size="size ?? 'lg'" />
    <component :is="level ?? 'h2'">{{ title }}</component>
    <p><slot /></p>
    <div v-if="$slots.acts" class="nb-acts"><slot name="acts" /></div>
  </div>
</template>

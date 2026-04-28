<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseNothing from "@/components/BaseNothing.vue";

// A page, or most of one, with nothing in it. In a tile that has more than that it is a BaseNothing.
defineProps<{ icon: string; colour?: string; title: string; level?: "h1" | "h2" }>();
</script>

<template>
  <section class="card nb-empty">
    <div class="card-body">
      <BaseNothing :icon="icon" :colour="colour" :title="title" :level="level" size="xl">
        <slot />
        <template v-if="$slots.acts" #acts><slot name="acts" /></template>
      </BaseNothing>
    </div>
  </section>
</template>

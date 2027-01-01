<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// What a page about one thing begins with: its picture, its name, a sentence that says how it is, and what can be done.
defineProps<{ title: string; level?: "h1" | "h2"; low?: boolean }>(); // low: there is much under it
</script>

<template>
  <header class="nb-hero" :class="{ 'nb-hero-low': low }">
    <slot name="picture" />
    <div class="nb-hero-words">
      <component :is="level ?? 'h1'">{{ title }}<slot name="chip" /></component>
      <p v-if="$slots.default"><slot /></p>
    </div>
    <div v-if="$slots.acts" class="nb-acts"><slot name="acts" /></div>
  </header>
</template>

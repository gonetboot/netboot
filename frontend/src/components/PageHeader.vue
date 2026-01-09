<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// What a page begins with: its title, a line about it, and what can be done there.
defineProps<{ title: string; lead?: string }>();
</script>

<template>
  <header class="nb-head">
    <div class="nb-head-words">
      <h1>{{ title }}</h1>
      <p v-if="lead">{{ lead }}</p>
    </div>
    <slot />
  </header>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AppSearch from "@/components/AppSearch.vue";

// What a page begins with: its title, a line about it, the search (find), and what can be done there. Which part of the
// page is seen is chosen before the search (tools).
defineProps<{ title: string; lead?: string; find?: boolean }>();
</script>

<template>
  <header class="nb-head">
    <div class="nb-head-words">
      <h1>{{ title }}</h1>
      <p v-if="lead">{{ lead }}</p>
    </div>
    <slot name="tools" />
    <AppSearch v-if="find" />
    <slot />
  </header>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { RouteLocationRaw } from "vue-router";

import type { Words } from "@/features/api-docs/reference";

// A sentence of the reference. What leads to another part of it is found by its title, wherever that stands.
defineProps<{ words: Words[]; find: (id: string) => RouteLocationRaw }>();
</script>

<template>
  <template v-for="({ kind, text, to }, i) in words" :key="i">
    <code v-if="kind === 'code'">{{ text }}</code>
    <strong v-else-if="kind === 'strong'">{{ text }}</strong>
    <RouterLink v-else-if="to?.startsWith('#')" :to="find(to.slice(1))">{{ text }}</RouterLink>
    <a v-else-if="to" :href="to" target="_blank" rel="noopener">{{ text }}</a>
    <template v-else>{{ text }}</template>
  </template>
</template>

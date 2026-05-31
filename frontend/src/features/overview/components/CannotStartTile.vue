<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import LoadersTile from "@/features/media/components/LoadersTile.vue";
import { useLoaders } from "@/features/media/loaders";
import { useSessionStore } from "@/stores/session";

// The bootloaders, while machines cannot start for want of them.
const session = useSessionStore();
const { loaders, load } = useLoaders();
</script>

<template>
  <LoadersTile v-if="loaders" :loaders="loaders" :may="session.can('operator')" @changed="load" />
</template>

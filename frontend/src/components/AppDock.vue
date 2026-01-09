<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRoute } from "vue-router";

import AppMenuEntry from "@/components/AppMenuEntry.vue";
import AppMore from "@/components/AppMore.vue";
import BaseSquare from "@/components/BaseSquare.vue";
import { DOCK, MENU } from "@/content/menu";

// The menu of a phone.
const route = useRoute();
const parts = MENU.flatMap((group) => group.parts).filter((part) => DOCK.includes(part.to));
const elsewhere = computed(() => !DOCK.includes(String(route.meta.part ?? route.name)));

const more = ref(false);
watch(
  () => route.path,
  () => (more.value = false),
);
</script>

<template>
  <nav class="nb-dock" aria-label="Main, on a phone">
    <AppMenuEntry v-for="part in parts" :key="part.to" :part="part" />
    <button type="button" :class="{ active: elsewhere }" aria-haspopup="dialog" @click="more = true">
      <BaseSquare icon="three-dots" colour="slate" />
      <span>More</span>
    </button>
  </nav>
  <AppMore v-if="more" @close="more = false" />
</template>

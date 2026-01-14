<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRoute } from "vue-router";

import AppMenuEntry from "@/components/AppMenuEntry.vue";
import AppMore from "@/components/AppMore.vue";
import BaseSquare from "@/components/BaseSquare.vue";
import { useMenu } from "@/composables/useMenu";
import { DOCK } from "@/content/menu";

// The menu of a phone.
const { here, menu } = useMenu();
const parts = computed(() => menu.value.flatMap((group) => group.parts).filter((part) => DOCK.includes(part.to)));

const route = useRoute();
const more = ref(false);
watch(
  () => route.path,
  () => (more.value = false),
);
</script>

<template>
  <nav class="nb-dock" aria-label="Main, on a phone">
    <AppMenuEntry v-for="part in parts" :key="part.to" :part="part" :here="part.to === here" />
    <button type="button" :class="{ active: !DOCK.includes(here) }" aria-haspopup="dialog" @click="more = true">
      <BaseSquare icon="three-dots" colour="slate" />
      <span>More</span>
    </button>
  </nav>
  <AppMore v-if="more" @close="more = false" />
</template>

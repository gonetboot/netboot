<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useRoute } from "vue-router";

import BaseSquare from "@/components/BaseSquare.vue";
import type { Part } from "@/content/menu";

const props = defineProps<{ part: Part }>();

const route = useRoute();
const here = computed(() => (route.meta.part ?? route.name) === props.part.to);
</script>

<template>
  <RouterLink
    :to="{ name: part.to }"
    :title="part.name"
    :class="{ active: here }"
    :aria-current="here ? 'page' : undefined"
  >
    <BaseSquare :icon="part.icon" :colour="part.colour" />
    <span>{{ part.name }}</span>
  </RouterLink>
</template>

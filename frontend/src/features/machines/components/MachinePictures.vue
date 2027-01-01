<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Machine } from "@/api/types";
import MachinePicture from "@/components/MachinePicture.vue";
import SystemPicture from "@/components/SystemPicture.vue";

// The machines that a window is about: one of them large, and of many the first and how many more there are.
const props = defineProps<{ machines: Machine[] }>();

const AT_MOST = 6;
const shown = computed(() => props.machines.slice(0, props.machines.length > AT_MOST ? AT_MOST - 1 : AT_MOST));
const more = computed(() => props.machines.length - shown.value.length);
</script>

<template>
  <SystemPicture v-if="machines.length === 1 && machines[0]!.icon" :system="machines[0]!.icon" size="lg" />
  <div v-else class="nb-pictures" aria-hidden="true">
    <MachinePicture v-for="machine in shown" :key="machine.id" :machine="machine" />
    <span v-if="more" class="nb-ico nb-ico-more">+{{ more.toLocaleString("en-US") }}</span>
  </div>
</template>

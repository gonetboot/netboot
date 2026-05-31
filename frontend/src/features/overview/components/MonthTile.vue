<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import type { Load } from "@/composables/useLoad";
import type { Installs } from "@/features/overview/api";
import InstallBars from "@/features/overview/components/InstallBars.vue";

// How many installs went well in the last 30 days, and when that was.
const props = defineProps<{ of: Load<Installs> }>();

const all = computed(() => props.of.data.value?.days.reduce((sum, day) => sum + day.finished, 0) ?? 0);
</script>

<template>
  <BaseTile title="Last 30 days">
    <template v-if="of.data.value">
      <p class="nb-figures">
        <span
          ><b>{{ all.toLocaleString("en-US") }}</b> {{ all === 1 ? "install" : "installs" }}</span
        >
      </p>
      <InstallBars :days="of.data.value.days" :dates="2" />
    </template>
    <p v-else class="text-body-secondary">{{ of.error.value }}</p>
  </BaseTile>
</template>

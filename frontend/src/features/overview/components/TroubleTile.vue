<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import NotRunning from "@/components/NotRunning.vue";
import type { Failed } from "@/utils/running";

// What does not run although it is meant to, and what that means for the machines.
const props = defineProps<{ failed: Failed[] }>();

const means = computed(() => (props.failed.length > 1 ? "Machines cannot start from here" : props.failed[0]!.means));
</script>

<template>
  <NotRunning :failed="failed" :means="means">
    <RouterLink class="btn btn-sm btn-soft" :to="{ name: 'settings-network-boot' }">{{
      failed.some(({ name }) => name === "TFTP") ? "Change the port" : "Change how it answers"
    }}</RouterLink>
  </NotRunning>
</template>

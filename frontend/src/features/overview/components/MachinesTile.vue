<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { RouteLocationRaw } from "vue-router";

import BaseTile from "@/components/BaseTile.vue";
import type { Some } from "@/features/overview/api";
import MachineApps from "@/features/overview/components/MachineApps.vue";

// The machines of a group, or those in none.
defineProps<{ title: string; note?: string; some: Some; rest: RouteLocationRaw }>();
</script>

<template>
  <BaseTile :title="title" :note="note"><MachineApps :some="some" :rest="rest" /></BaseTile>
</template>

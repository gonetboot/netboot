<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { Alarm } from "@/stores/status";

// What is wrong with this server, for as long as it is. Where it leads says more, at its top.
defineProps<{ alarm: Alarm }>();
const toTop = (): void => window.scrollTo({ top: 0 }); // for whoever is there already
</script>

<template>
  <RouterLink class="nb-alarm" :to="{ name: alarm.to }" :title="alarm.words" @click="toTop">
    <i class="bi bi-exclamation-circle-fill" aria-hidden="true"></i>
    <span>{{ alarm.words }}</span>
  </RouterLink>
</template>

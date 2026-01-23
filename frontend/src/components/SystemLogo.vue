<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { lookOf } from "@/content/systems";

// The logo of a system, or an icon where it has none, as large as what it is on says.
defineProps<{ system: string }>();
</script>

<template>
  <svg v-if="lookOf(system).logo" viewBox="0 0 24 24" fill="currentColor"><path :d="lookOf(system).logo" /></svg>
  <i v-else class="bi" :class="`bi-${lookOf(system).icon}`"></i>
</template>

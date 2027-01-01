<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// A word beside a name, in a colour where that means something.
defineProps<{ tone?: "success" | "danger" | "warning" | "primary" | "violet"; icon?: string }>();
</script>

<template>
  <span class="badge" :class="tone && `bg-${tone}-subtle text-${tone}-emphasis`"
    ><i v-if="icon" class="bi" :class="`bi-${icon}`" aria-hidden="true"></i><slot
  /></span>
</template>

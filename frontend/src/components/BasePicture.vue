<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The picture of something: an icon on a square of its own colour, or on a plain one. What it is always stands beside it,
// so it is not read out.
defineProps<{ icon: string; colour?: string; size?: "sm" | "lg" | "xl"; round?: boolean }>();
</script>

<template>
  <span
    class="nb-ico"
    :class="[colour ? `nb-${colour}` : 'nb-ico-plain', size && `nb-ico-${size}`, { 'nb-ico-round': round }]"
    aria-hidden="true"
    ><i class="bi" :class="`bi-${icon}`"></i
  ></span>
</template>

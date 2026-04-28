<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The picture of something: an icon on a square of its own colour, or on a plain one, or in a dashed one for what is not
// there (none). What it is always stands beside it, so it is not read out. It can have a BaseMark at its corner.
defineProps<{ icon: string; colour?: string; size?: "xs" | "sm" | "lg" | "xl"; round?: boolean; none?: boolean }>();
</script>

<template>
  <span
    class="nb-ico"
    :class="[
      none ? 'nb-ico-none' : colour ? `nb-${colour}` : 'nb-ico-plain',
      size && `nb-ico-${size}`,
      { 'nb-ico-round': round },
    ]"
    aria-hidden="true"
    ><i class="bi" :class="`bi-${icon}`"></i><slot
  /></span>
</template>

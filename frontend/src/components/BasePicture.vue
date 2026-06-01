<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The picture of something: an icon on a square of its own colour, or on a plain one, or in a dashed one for what is not
// there (none). It has no colour yet while it only comes later (waiting). What it is always stands beside it, so it is not
// read out. It can have a BaseMark at its corner.
defineProps<{
  icon: string;
  colour?: string;
  size?: "xs" | "sm" | "lg" | "xl";
  round?: boolean;
  none?: boolean;
  waiting?: boolean;
}>();
</script>

<template>
  <span
    class="nb-ico"
    :class="[
      none ? 'nb-ico-none' : waiting ? 'nb-ico-waiting' : colour ? `nb-${colour}` : 'nb-ico-plain',
      size && `nb-ico-${size}`,
      { 'nb-ico-round': round },
    ]"
    aria-hidden="true"
    ><i class="bi" :class="`bi-${icon}`"></i><slot
  /></span>
</template>

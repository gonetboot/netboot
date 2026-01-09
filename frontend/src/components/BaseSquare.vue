<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The small square with an icon that stands before a name in a menu.
defineProps<{ icon: string; colour?: string }>();
</script>

<template>
  <span class="nb-square" :class="colour && `nb-${colour}`" aria-hidden="true"
    ><i class="bi" :class="`bi-${icon}`"></i
  ></span>
</template>

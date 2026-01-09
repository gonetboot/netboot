<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The logo, drawn here and nowhere else: the key that one presses to boot from the network.
defineProps<{ large?: boolean }>();
</script>

<template>
  <span class="nb-key" :class="{ 'nb-key-lg': large }" aria-hidden="true"><span>F12</span></span>
</template>

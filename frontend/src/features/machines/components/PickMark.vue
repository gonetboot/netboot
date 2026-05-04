<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// Over the picture of a machine while somebody picks: whether it is one of those. The button that it is on says so in words.
defineProps<{ on: boolean }>();
</script>

<template>
  <span class="nb-check" :class="{ 'nb-check-off': !on }" aria-hidden="true"><i class="bi bi-check-lg"></i></span>
</template>

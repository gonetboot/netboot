<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// A tile with what is seldom wanted: there is only its title until somebody opens it.
defineProps<{ title: string }>();
const open = defineModel<boolean>("open", { default: false });
</script>

<template>
  <details class="card nb-fold" :open="open" @toggle="open = ($event.target as HTMLDetailsElement).open">
    <summary>
      <h2>{{ title }}</h2>
      <i class="bi bi-chevron-down" aria-hidden="true"></i>
    </summary>
    <div class="card-body"><slot /></div>
  </details>
</template>

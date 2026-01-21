<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The line beneath a field: what is wrong with it, or else what sets it where the server starts, or else what to know.
defineProps<{ id: string; help?: string; wrong?: string; fixed?: string }>();
</script>

<template>
  <div v-if="wrong" :id="id" class="invalid-feedback">{{ wrong }}</div>
  <div v-else :id="id" class="form-text">
    <template v-if="fixed"
      >Set by <code>{{ fixed }}</code> where this server starts.</template
    >
    <slot v-else>{{ help }}</slot>
  </div>
</template>

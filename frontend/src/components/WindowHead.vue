<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The title of a window, and the cross that closes it.
defineProps<{ id: string; title: string; lead?: string }>();
defineEmits<{ close: [] }>();
</script>

<template>
  <header>
    <div>
      <h2 :id="id">{{ title }}</h2>
      <p v-if="lead">{{ lead }}</p>
    </div>
    <button type="button" class="nb-close" aria-label="Close" @click="$emit('close')">
      <i class="bi bi-x-lg" aria-hidden="true"></i>
    </button>
  </header>
</template>

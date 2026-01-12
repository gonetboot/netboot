<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// A line that has to be read before what stands under it. One that comes up after a press of a button is given the role
// alert, so that it is read out.
withDefaults(defineProps<{ tone?: "danger" | "warning" | "success"; icon?: string }>(), {
  tone: undefined,
  icon: "exclamation-triangle-fill",
});
</script>

<template>
  <div class="alert" :class="tone && `alert-${tone}`">
    <i class="bi" :class="`bi-${icon}`" aria-hidden="true"></i>
    <p><slot /></p>
    <slot name="end" />
  </div>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// What there is to see where there is nothing: an icon, what is missing, a sentence about it, and what can be done.
defineProps<{ icon: string; title: string; level?: "h1" | "h2" }>();
</script>

<template>
  <section class="card nb-empty">
    <div class="card-body">
      <span class="nb-ico nb-ico-xl nb-ico-none" aria-hidden="true"><i class="bi" :class="`bi-${icon}`"></i></span>
      <component :is="level ?? 'h2'">{{ title }}</component>
      <p><slot /></p>
      <div v-if="$slots.acts" class="nb-acts"><slot name="acts" /></div>
    </div>
  </section>
</template>

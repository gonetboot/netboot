<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// What pages are made of: a card, with a title and a word about it where it needs them.
defineProps<{ title?: string; note?: string }>();
</script>

<template>
  <section class="card">
    <div class="card-body">
      <header v-if="title" class="nb-tile-head">
        <h2>{{ title }}</h2>
        <span v-if="note || $slots.note"
          ><slot name="note">{{ note }}</slot></span
        >
        <slot name="end" />
      </header>
      <slot />
    </div>
  </section>
</template>

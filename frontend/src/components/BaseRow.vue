<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from "vue-router";

// One of a list (.nb-rows): its picture, its name with a word beside it, a line about it, and at its end what can be done.
// One that leads somewhere is pressed as a whole, and has an arrow for that unless its list is too dense for one (plain).
// On a phone what is at the end can stand under it.
defineProps<{ name: string; to?: RouteLocationRaw; plain?: boolean; under?: boolean }>();
</script>

<template>
  <li>
    <component :is="to ? RouterLink : 'div'" class="nb-row" :to="to">
      <slot name="picture" />
      <div class="nb-row-words">
        <b>{{ name }}<slot name="chip" /></b>
        <slot />
      </div>
      <div v-if="(to && !plain) || $slots.end" class="nb-row-end" :class="{ 'nb-row-under': under }">
        <slot name="end" />
        <i v-if="to && !plain" class="bi bi-chevron-right" aria-hidden="true"></i>
      </div>
    </component>
  </li>
</template>

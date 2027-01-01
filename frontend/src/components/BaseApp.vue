<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from "vue-router";

import type { Tone } from "@/content/states";

// A picture with a name under it, and a word where there is something to say, as in .nb-apps. It leads somewhere, or is a
// button, or is only to be seen.
defineProps<{ name: string; word?: string; tone?: Tone; to?: RouteLocationRaw; button?: boolean }>();
</script>

<template>
  <component
    :is="to ? RouterLink : button ? 'button' : 'span'"
    class="nb-app"
    :class="{ 'nb-app-short': /^\S{1,12}$/.test(name) }"
    :to="to"
    :type="button ? 'button' : undefined"
  >
    <slot />
    <span
      >{{ name }}<small v-if="word" :class="tone && `nb-word-${tone}`">{{ word }}</small></span
    >
  </component>
</template>

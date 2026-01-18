<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from "vue-router";

// One of what a menu opens with: it leads somewhere, or does something when it is pressed.
defineProps<{ icon: string; to?: RouteLocationRaw; bad?: boolean }>(); // bad: something is lost by it
</script>

<template>
  <component
    :is="to ? RouterLink : 'button'"
    class="dropdown-item"
    :class="{ 'nb-bad': bad }"
    :to="to"
    :type="to ? undefined : 'button'"
  >
    <i class="bi" :class="`bi-${icon}`" aria-hidden="true"></i><slot />
  </component>
</template>

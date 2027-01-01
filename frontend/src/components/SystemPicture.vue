<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import SystemLogo from "@/components/SystemLogo.vue";
import { lookOf } from "@/content/systems";

// The picture of a system: its logo on its colour. It is grey while something only waits to boot it, and fills from the
// foot while it is installed (percent). A mark at its corner goes into the slot.
defineProps<{ system: string; size?: "xs" | "sm" | "lg" | "xl"; waiting?: boolean; percent?: number }>();
</script>

<template>
  <span
    class="nb-ico"
    :class="[
      `nb-of-${lookOf(system).name}`,
      size && `nb-ico-${size}`,
      { 'nb-ico-waiting': waiting, 'nb-ico-filling': percent !== undefined },
    ]"
    aria-hidden="true"
  >
    <SystemLogo :system="system" />
    <span v-if="percent !== undefined" class="nb-ico-filled" :style="{ '--nb-percent': percent }">
      <SystemLogo :system="system" />
    </span>
    <slot />
  </span>
</template>

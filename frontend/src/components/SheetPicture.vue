<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import SystemLogo from "@/components/SystemLogo.vue";
import { lookOf } from "@/content/systems";

// An answer file is a sheet of paper, with the logo of whose installer reads it.
defineProps<{ system: string; size?: "sm" | "xl" }>();
</script>

<template>
  <span class="nb-sheet" :class="[`nb-of-${lookOf(system).name}`, size && `nb-sheet-${size}`]" aria-hidden="true">
    <svg viewBox="0 0 46 58">
      <path d="M6 .75h24.5L45.25 15.5V52A5.25 5.25 0 0 1 40 57.25H6A5.25 5.25 0 0 1 .75 52V6A5.25 5.25 0 0 1 6 .75Z" />
      <path d="M30.5.75V11a4.5 4.5 0 0 0 4.5 4.5h10.25Z" />
    </svg>
    <span><SystemLogo :system="system" /></span>
  </span>
</template>

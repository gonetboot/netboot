<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { Machine } from "@/api/types";
import MachinePicture from "@/components/MachinePicture.vue";

// A group is a folder with its machines in it, as on the first screen of a phone: the first nine, as each is doing.
defineProps<{ machines: Pick<Machine, "id" | "state" | "icon" | "percent">[]; size?: "xs" | "sm" | "xl" }>();
</script>

<template>
  <span
    class="nb-folder"
    :class="[size && `nb-folder-${size}`, { 'nb-folder-empty': machines.length === 0 }]"
    aria-hidden="true"
  >
    <MachinePicture v-for="machine in machines.slice(0, 9)" :key="machine.id" :machine="machine" />
    <i v-if="machines.length === 0" class="bi bi-plus-lg"></i>
  </span>
</template>

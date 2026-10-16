<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { Machine } from "@/api/types";
import BaseApp from "@/components/BaseApp.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import { STATES } from "@/content/states";
import { wordFor } from "@/utils/machines";
import { pageOf } from "@/utils/pages";

// A machine as it is met everywhere: what it boots and how it is doing, its name, and a word where one is needed. It leads
// to its page, or is a button. One that is only named (bare) has no word, and a page may know a better one.
defineProps<{ machine: Machine; size?: "lg" | "xl"; button?: boolean; bare?: boolean; word?: string }>();
</script>

<template>
  <BaseApp
    :name="machine.name"
    :word="bare ? '' : (word ?? wordFor(machine))"
    :tone="STATES[machine.state].tone"
    :to="button ? undefined : pageOf('machine', machine)"
    :button="button"
  >
    <MachinePicture :machine="machine" :size="size" />
    <slot />
  </BaseApp>
</template>

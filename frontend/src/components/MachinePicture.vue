<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Machine } from "@/api/types";
import BaseMark from "@/components/BaseMark.vue";
import BasePicture from "@/components/BasePicture.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { STATES } from "@/content/states";

// A machine is the logo of what it boots, drawn as it is doing. The words for that stand beside it, so none are read out.
const props = defineProps<{ machine: Pick<Machine, "state" | "icon" | "percent">; size?: "xs" | "sm" | "lg" | "xl" }>();

const words = computed(() => STATES[props.machine.state]);
const filling = computed(() => ["booting", "installing", "silent"].includes(props.machine.state));
const waiting = computed(() => ["ready", "cannot_boot"].includes(props.machine.state));
const marked = computed(() => ["ready", "cannot_boot", "silent", "stopped"].includes(props.machine.state));
</script>

<template>
  <BasePicture v-if="machine.state === 'nothing'" :icon="words.icon" none :size="size" />
  <SystemPicture
    v-else
    :system="machine.icon"
    :size="size"
    :waiting="waiting"
    :percent="filling ? machine.percent : undefined"
  >
    <BaseMark v-if="marked" :icon="words.icon" :tone="words.tone" />
  </SystemPicture>
</template>

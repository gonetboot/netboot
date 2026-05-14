<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import type { Listed } from "@/features/machines/api";
import { wrongMAC } from "@/features/machines/macs";
import { macTaken } from "@/features/machines/taken";

// The MAC of an interface, by which a machine is known when it asks to boot. One that somebody writes for the first time is
// not called too short until they have left the field.
const props = defineProps<{ machines: Listed[]; me?: number; wrong?: string }>();
const mac = defineModel<string>({ required: true });

const written = ref(mac.value !== "");
const says = computed(
  () => macTaken(mac.value, props.machines, props.me) || (written.value && wrongMAC(mac.value)) || props.wrong,
);
</script>

<template>
  <BaseField v-model="mac" label="MAC address" mono :wrong="says" @blur="written ||= mac !== ''" />
</template>

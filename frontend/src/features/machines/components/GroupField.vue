<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import SelectField from "@/components/SelectField.vue";
import type { GroupOfThem } from "@/features/machines/api";

// Which group a machine is in, by its number, and 0 for none.
const props = defineProps<{ groups: GroupOfThem[]; help?: string; wrong?: string }>();
const group = defineModel<number>({ required: true });

const options = computed(() => [
  { value: 0, name: "No group" },
  ...props.groups.map(({ id, name }) => ({ value: id, name })),
]);
</script>

<template>
  <SelectField v-model="group" label="Group" :options="options" :help="help" :wrong="wrong" />
</template>

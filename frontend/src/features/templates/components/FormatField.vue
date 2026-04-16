<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseTick from "@/components/BaseTick.vue";
import SelectField from "@/components/SelectField.vue";
import type { Field } from "@/features/templates/api";

// What a format asks about something that goes into a file. All of its answers are words, as they are written there.
defineProps<{ field: Field; wrong?: string }>();
const value = defineModel<string>({ required: true });
const on = computed({ get: () => value.value === "true", set: (now) => (value.value = String(now)) });
</script>

<template>
  <BaseTick v-if="field.type === 'boolean'" v-model="on" :label="field.label" :about="field.help" />
  <SelectField
    v-else-if="field.type === 'choice'"
    v-model="value"
    :label="field.label"
    :options="field.options"
    :help="field.help"
    :wrong="wrong"
  />
  <BaseField v-else v-model="value" :label="field.label" mono :help="field.help" :wrong="wrong" />
</template>

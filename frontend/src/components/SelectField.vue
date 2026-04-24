<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
export interface Option<T> {
  value: T;
  name: string;
}
</script>

<script setup lang="ts" generic="T extends string | number">
import BaseLabelled from "@/components/BaseLabelled.vue";

// A field to choose one of several from. As for a BaseField, a variable can set it (fixed).
defineProps<{
  label: string;
  options: Option<T>[];
  optional?: string;
  help?: string;
  wrong?: string;
  fixed?: string;
}>();
const value = defineModel<T>({ required: true });
</script>

<template>
  <BaseLabelled v-slot="{ id, line }" :label="label" :optional="optional" :help="help" :wrong="wrong" :fixed="fixed">
    <select
      :id="id"
      v-model="value"
      class="form-select"
      :class="{ 'is-invalid': wrong }"
      :disabled="!!fixed"
      :aria-invalid="wrong ? true : undefined"
      :aria-describedby="line"
    >
      <option v-for="option in options" :key="option.value" :value="option.value">{{ option.name }}</option>
    </select>
  </BaseLabelled>
</template>

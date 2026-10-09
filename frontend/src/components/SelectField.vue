<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
export interface Option<T> {
  value: T;
  name: string;
  under?: string; // a heading, for those that come last
}
</script>

<script setup lang="ts" generic="T extends string | number">
import { computed } from "vue";

import BaseLabelled from "@/components/BaseLabelled.vue";

// A field to choose one of several from. As for a BaseField, a variable can set it (fixed).
const props = defineProps<{
  label: string;
  options: Option<T>[];
  optional?: string;
  help?: string;
  wrong?: string;
  fixed?: string;
}>();
const value = defineModel<T>({ required: true });

const first = computed(() => props.options.filter(({ under }) => !under));
const others = computed(() => Map.groupBy(props.options, ({ under }) => under ?? ""));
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
      <option v-for="option in first" :key="option.value" :value="option.value">{{ option.name }}</option>
      <template v-for="[under, some] in others" :key="under">
        <optgroup v-if="under" :label="under">
          <option v-for="option in some" :key="option.value" :value="option.value">{{ option.name }}</option>
        </optgroup>
      </template>
    </select>
  </BaseLabelled>
</template>

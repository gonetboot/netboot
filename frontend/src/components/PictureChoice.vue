<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
export interface Choice<T> {
  value: T;
  name: string;
  says?: string;
}
</script>

<script setup lang="ts" generic="T extends string | number, C extends Choice<T>">
import { computed, useId, useSlots } from "vue";

import FieldLine from "@/components/FieldLine.vue";

// One of several, each with its picture: beside each other, or one under the other where there is more to say of each
// (rows). Where there is something to read in the pictures they are large, with a sentence under each. The picture goes
// into the slot. It takes the same words as a field does (BaseLabelled).
const props = defineProps<{
  label: string;
  bare?: boolean; // the label is only heard
  choices: C[];
  short?: boolean; // there is only a word under each
  rows?: boolean;
  large?: boolean;
  help?: string;
  wrong?: string;
  fixed?: string;
}>();
const value = defineModel<T>({ required: true });

const id = useId();
const slots = useSlots();
const line = computed(() => (props.wrong || props.fixed || props.help || slots.help ? `${id}-line` : undefined));
const each = computed(() => (props.rows ? "option" : props.large ? "poster" : "pick"));
</script>

<template>
  <fieldset :aria-describedby="line" :disabled="!!fixed">
    <legend class="form-label" :class="{ 'visually-hidden': bare }">{{ label }}</legend>
    <div :class="[`nb-${each}s`, { 'nb-picks-short': short }]">
      <label v-for="choice in choices" :key="choice.value" :class="`nb-${each}`">
        <input v-model="value" type="radio" :name="id" :value="choice.value" />
        <slot :choice="choice" />
        <span class="nb-pick-words"
          ><b>{{ choice.name }}</b
          ><template v-if="choice.says">{{ choice.says }}</template></span
        >
        <span class="nb-check" aria-hidden="true"><i class="bi bi-check-lg"></i></span>
      </label>
    </div>
    <FieldLine v-if="line" :id="line" :wrong="wrong" :fixed="fixed">
      <slot name="help">{{ help }}</slot>
    </FieldLine>
  </fieldset>
</template>

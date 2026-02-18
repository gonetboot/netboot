<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
export interface Card<T> {
  value: T;
  name: string;
  says?: string;
}
</script>

<script setup lang="ts" generic="T extends string">
import { computed, useId, useSlots } from "vue";

import FieldLine from "@/components/FieldLine.vue";

// One of a few, each a card that says what it is. It takes the same words as a field does (BaseLabelled).
const props = defineProps<{
  label: string;
  bare?: boolean; // the label is only heard
  cards: Card<T>[];
  short?: boolean; // there is only a word or two on each
  long?: boolean; // there is a sentence on each
  help?: string;
  wrong?: string;
  fixed?: string;
}>();
const value = defineModel<T>({ required: true });

const id = useId();
const slots = useSlots();
const line = computed(() => (props.wrong || props.fixed || props.help || slots.help ? `${id}-line` : undefined));
</script>

<template>
  <fieldset :aria-describedby="line" :disabled="!!fixed">
    <legend class="form-label" :class="{ 'visually-hidden': bare }">{{ label }}</legend>
    <div class="nb-cards" :class="{ 'nb-cards-short': short, 'nb-cards-long': long }">
      <label v-for="card in cards" :key="card.value" class="nb-choice">
        <input v-model="value" type="radio" :name="id" :value="card.value" />
        <span>
          <b>{{ card.name }}</b>{{ card.says }}
        </span>
      </label>
    </div>
    <FieldLine v-if="line" :id="line" :wrong="wrong" :fixed="fixed">
      <slot name="help">{{ help }}</slot>
    </FieldLine>
  </fieldset>
</template>

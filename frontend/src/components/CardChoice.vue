<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
export interface Card<T> {
  value: T;
  name: string;
  says?: string;
}
</script>

<script setup lang="ts" generic="T extends string">
import { useId } from "vue";

// One of a few, each a card that says what it is.
defineProps<{ label: string; cards: Card<T>[]; bare?: boolean; help?: string; wrong?: string }>(); // bare: the label is only heard
const value = defineModel<T>({ required: true });
const id = useId();
</script>

<template>
  <fieldset :aria-describedby="wrong || help ? `${id}-more` : undefined">
    <legend class="form-label" :class="{ 'visually-hidden': bare }">{{ label }}</legend>
    <div class="nb-cards">
      <label v-for="card in cards" :key="card.value" class="nb-choice">
        <input v-model="value" type="radio" :name="id" :value="card.value" />
        <span>
          <b>{{ card.name }}</b>{{ card.says }}
        </span>
      </label>
    </div>
    <div v-if="wrong || help" :id="`${id}-more`" :class="wrong ? 'invalid-feedback' : 'form-text'">
      {{ wrong || help }}
    </div>
  </fieldset>
</template>

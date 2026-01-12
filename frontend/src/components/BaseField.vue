<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useAttrs, useId, useTemplateRef } from "vue";

// A field to write in: its name above it, and under it what is wrong, or else what to know. What else is said of it, such
// as autocomplete, goes to the field itself, and a class to the whole.
defineOptions({ inheritAttrs: false });
const props = defineProps<{ label: string; optional?: string; help?: string; wrong?: string; mono?: boolean }>();
const value = defineModel<string>({ required: true });

const id = useId();
const more = computed(() => props.wrong || props.help);
const { class: ofTheWhole, ...ofTheField } = useAttrs();

const field = useTemplateRef<HTMLInputElement>("field");
defineExpose({ focus: () => field.value?.focus() });
</script>

<template>
  <div :class="ofTheWhole">
    <label class="form-label" :for="id">
      {{ label }}<small v-if="optional">{{ ` ${optional}` }}</small>
    </label>
    <input
      :id="id"
      ref="field"
      v-model="value"
      type="text"
      autocomplete="off"
      autocapitalize="none"
      spellcheck="false"
      v-bind="ofTheField"
      class="form-control"
      :class="{ 'is-invalid': wrong, 'nb-mono': mono }"
      :aria-invalid="wrong ? true : undefined"
      :aria-describedby="more ? `${id}-more` : undefined"
    />
    <div v-if="more" :id="`${id}-more`" :class="wrong ? 'invalid-feedback' : 'form-text'">{{ more }}</div>
  </div>
</template>

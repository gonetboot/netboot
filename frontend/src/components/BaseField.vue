<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useAttrs, useTemplateRef } from "vue";

import BaseLabelled from "@/components/BaseLabelled.vue";

// A field to write in. What else is said of it, such as autocomplete, goes to the field itself, and a class to the whole.
defineOptions({ inheritAttrs: false });
defineProps<{
  label: string;
  optional?: string;
  help?: string;
  wrong?: string;
  mono?: boolean;
}>();
const value = defineModel<string>({ required: true });

const attrs = useAttrs();
const ofTheField = computed(() => ({ ...attrs, class: undefined }));

const field = useTemplateRef<HTMLInputElement>("field");
defineExpose({ focus: () => field.value?.focus() });
</script>

<template>
  <BaseLabelled
    v-slot="{ id, line }"
    :label="label"
    :optional="optional"
    :help="help"
    :wrong="wrong"
    :class="attrs.class"
  >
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
      :aria-describedby="line"
    />
  </BaseLabelled>
</template>

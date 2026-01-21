<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useAttrs, useTemplateRef } from "vue";

import BaseLabelled from "@/components/BaseLabelled.vue";

// A field to write in. What else is said of it, such as autocomplete, goes to the field itself, and a class to the whole.
// One that is set where the server starts (fixed: by which variable) can be read here and not changed.
defineOptions({ inheritAttrs: false });
defineProps<{
  label: string;
  optional?: string;
  help?: string;
  wrong?: string;
  fixed?: string;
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
    :fixed="fixed"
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
      :disabled="!!fixed"
      v-bind="ofTheField"
      class="form-control"
      :class="{ 'is-invalid': wrong, 'nb-mono': mono }"
      :aria-invalid="wrong ? true : undefined"
      :aria-describedby="line"
    />
  </BaseLabelled>
</template>

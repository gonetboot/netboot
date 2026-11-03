<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useAttrs, useTemplateRef } from "vue";

import BaseLabelled from "@/components/BaseLabelled.vue";

// A field to write in. What else is said of it, such as autocomplete, goes to the field itself, and a class to the whole.
// What to know about it can have a link in it, in the slot of that name (help).
defineOptions({ inheritAttrs: false });
defineProps<{
  label: string;
  optional?: string;
  help?: string;
  wrong?: string;
  mono?: boolean;
  secret?: boolean; // for a password of something else than Netboot: see nb-secret
}>();
const value = defineModel<string>({ required: true });

const attrs = useAttrs();
const ofTheField = computed(() => ({ ...attrs, class: undefined }));

const field = useTemplateRef<HTMLInputElement>("field");
defineExpose({ focus: () => field.value?.focus() });
</script>

<template>
  <BaseLabelled :label="label" :optional="optional" :help="help" :wrong="wrong" :class="attrs.class">
    <template #default="{ id, line }">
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
        :class="{ 'is-invalid': wrong, 'nb-mono': mono, 'nb-secret': secret }"
        :aria-invalid="wrong ? true : undefined"
        :aria-describedby="line"
      />
    </template>
    <template v-if="$slots.help" #help><slot name="help" /></template>
  </BaseLabelled>
</template>

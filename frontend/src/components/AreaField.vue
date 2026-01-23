<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useAttrs } from "vue";

import BaseLabelled from "@/components/BaseLabelled.vue";

// A field for more than one line. What else is said of it, such as rows, goes to the field itself, and a class to the
// whole. Lines that mean something by themselves are not broken (lines).
defineOptions({ inheritAttrs: false });
defineProps<{ label: string; optional?: string; help?: string; wrong?: string; mono?: boolean; lines?: boolean }>();
const value = defineModel<string>({ required: true });

const attrs = useAttrs();
const ofTheField = computed(() => ({ ...attrs, class: undefined }));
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
    <textarea
      :id="id"
      v-model="value"
      rows="3"
      autocapitalize="none"
      :spellcheck="!mono"
      :wrap="lines ? 'off' : undefined"
      v-bind="ofTheField"
      class="form-control"
      :class="{ 'is-invalid': wrong, 'nb-mono': mono }"
      :aria-invalid="wrong ? true : undefined"
      :aria-describedby="line"
    ></textarea>
  </BaseLabelled>
</template>

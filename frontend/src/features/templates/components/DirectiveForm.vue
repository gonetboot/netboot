<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref, watch } from "vue";

import BaseNote from "@/components/BaseNote.vue";
import { useAction } from "@/composables/useAction";
import type { Directive, Values } from "@/features/templates/api";
import FormatField from "@/features/templates/components/FormatField.vue";
import type { Placing } from "@/features/templates/composables/usePlacing";
import { useWhileWriting } from "@/features/templates/composables/useWhileWriting";

// What there is to say about a directive before it goes into the file, and the line that it goes to, which is shown.
const props = defineProps<{ directive: Directive; placing: Placing }>();
const emit = defineEmits<{ close: [] }>();

const values = ref<Values>(Object.fromEntries(props.directive.fields.map((field) => [field.name, field.default])));
const { answer: line } = useWhileWriting([props.placing.text], (signal) =>
  props.placing.where(props.directive.id, signal),
);

// Only the first time: whoever goes on writing elsewhere is not to be pulled away.
watch(line, (now) => props.placing.show(now!), { once: true });

const { run, error, fields } = useAction(async () => {
  await props.placing.put(props.directive.id, values.value);
  emit("close");
});
</script>

<template>
  <form class="nb-form" novalidate @submit.prevent="run">
    <BaseNote v-if="error && !Object.keys(fields).length" tone="danger" role="alert">{{ error }}</BaseNote>
    <FormatField
      v-for="field in directive.fields"
      :key="field.name"
      v-model="values[field.name]!"
      :field="field"
      :wrong="fields[field.name]"
    />
    <div class="nb-acts">
      <button type="submit" class="btn btn-sm btn-primary">{{ line ? `Insert at line ${line}` : "Insert" }}</button>
      <button type="button" class="btn btn-sm btn-soft" @click="emit('close')">Cancel</button>
    </div>
  </form>
</template>

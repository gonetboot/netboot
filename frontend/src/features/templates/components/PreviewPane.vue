<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref, watch } from "vue";

import BaseNote from "@/components/BaseNote.vue";
import CodeLines from "@/components/CodeLines.vue";
import CopyButton from "@/components/CopyButton.vue";
import { previewTemplate, type TemplateInFull } from "@/features/templates/api";
import { useWhileWriting } from "@/features/templates/composables/useWhileWriting";
import type { Written } from "@/features/templates/composables/useWriting";

// The file as it stands in the editor, with the values of a machine filled in: one that boots it, or one that is made up.
const props = defineProps<{ template: TemplateInFull; written: Written }>();
const emit = defineEmits<{ goTo: [line: number, keyboard: boolean] }>();

const machine = ref(props.template.machines[0]?.id ?? 0);
const { answer, error, ask } = useWhileWriting([() => props.written.body, () => props.written.format], (signal) => {
  const { body, format } = props.written;
  return previewTemplate(props.template.id, { body, format }, machine.value || undefined, signal);
});
watch(machine, ask);
</script>

<template>
  <div class="nb-sent">
    <select v-model="machine" class="form-select" aria-label="Written for">
      <option :value="0">Written for an example machine</option>
      <option v-for="one in template.machines" :key="one.id" :value="one.id">Written for {{ one.name }}</option>
    </select>
    <CopyButton v-if="answer?.text" :value="answer.text" />
  </div>
  <BaseNote v-if="error" tone="danger" role="alert">{{ error }}</BaseNote>
  <p v-else-if="!answer" class="nb-beside-say" role="status">Filling it in</p>
  <BaseNote v-else-if="answer.error" tone="warning">
    {{ answer.error }}
    <template v-if="answer.snippet">
      That is in the snippet “{{ answer.snippet }}”<template v-if="answer.line">, on line {{ answer.line }}</template
      >.
    </template>
    <template v-if="answer.line && !answer.snippet" #end>
      <button type="button" class="nb-to-line" @click="emit('goTo', answer.line, $event.detail === 0)">
        Line {{ answer.line }}
      </button>
    </template>
  </BaseNote>
  <CodeLines v-else :text="answer.text" :format="written.format" label="What the machine would be sent" />
</template>

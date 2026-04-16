<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Directive } from "@/features/templates/api";
import DirectiveForm from "@/features/templates/components/DirectiveForm.vue";
import PartItem from "@/features/templates/components/PartItem.vue";
import type { Placing } from "@/features/templates/composables/usePlacing";

// A setting of a format. One with fields is asked about before it goes into the file, and so is another one of those that
// a file can have several of.
const props = defineProps<{ directive: Directive; line?: number; may: boolean; placing: Placing }>();
const emit = defineEmits<{ goTo: [line: number, keyboard: boolean] }>();
const open = defineModel<boolean>("open", { required: true });

const asks = computed(() => props.may && (!props.line || props.directive.repeatable));

function add(): void {
  if (props.directive.fields.length) open.value = true;
  else void props.placing.add(props.directive.id);
}
</script>

<template>
  <PartItem
    v-model:open="open"
    :name="directive.label"
    :about="directive.description"
    :line="line"
    :act="may ? 'Add' : undefined"
    @act="add"
    @go-to="(to, keyboard) => emit('goTo', to, keyboard)"
  >
    <template v-if="asks" #default>
      <DirectiveForm :directive="directive" :placing="placing" @close="open = false" />
    </template>
  </PartItem>
</template>

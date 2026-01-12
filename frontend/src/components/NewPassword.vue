<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from "vue";

import BaseField from "@/components/BaseField.vue";

// Somebody's new password, twice. What is wrong is not said while they are still writing it, but once they have gone on
// from the field, or want it saved.
const props = defineProps<{ label: string; help: string; wrong?: string }>(); // wrong: what the server says of it
const password = defineModel<string>({ required: true });

const SHORTEST = 12; // the server's rule, and its words

const again = ref("");
const left = ref(false);
const leftAgain = ref(false);

const short = computed(() => {
  const long = [...password.value].length;
  return long < SHORTEST ? `It has ${long} ${long === 1 ? "character" : "characters"}, and needs at least 12.` : "";
});
const differs = computed(() => (again.value === password.value ? "" : "The two are not the same."));
const first = computed(() => (left.value ? short.value : "") || (props.wrong ?? ""));
const second = computed(() => (leftAgain.value ? differs.value : ""));

const field = useTemplateRef("field");
const fieldAgain = useTemplateRef("fieldAgain");

// check says whether it can be saved. If not, it says why, and puts whoever it is where that can be changed.
function check(): boolean {
  left.value = leftAgain.value = true;
  if (short.value) field.value?.focus();
  else if (differs.value) fieldAgain.value?.focus();
  return !short.value && !differs.value;
}

// wrong is whether there is something to put right before it can be saved. What the server says of it does not count: it
// is asked again.
defineExpose({ check, wrong: computed(() => (left.value && !!short.value) || !!second.value) });
</script>

<template>
  <BaseField
    ref="field"
    v-model="password"
    :label="label"
    type="password"
    autocomplete="new-password"
    :help="help"
    :wrong="first"
    @blur="left ||= password !== ''"
  />
  <BaseField
    ref="fieldAgain"
    v-model="again"
    :label="`${label} again`"
    type="password"
    autocomplete="new-password"
    :wrong="second"
    @blur="leftAgain ||= again !== ''"
  />
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Edition } from "@/api/types";
import BaseField from "@/components/BaseField.vue";
import SelectField from "@/components/SelectField.vue";
import type { Load } from "@/composables/useLoad";
import { inWords } from "@/utils/words";

// Which of the systems in an image of Windows is installed, and the first one when nobody says. Where the image is not on
// this server nobody knows what is in it, and then it takes a number.
const props = defineProps<{ of: Load<Edition[]>; wrong?: string }>();
const chosen = defineModel<string>({ required: true });

const all = computed(() => props.of.data.value ?? []);
const reading = computed(() => !props.of.data.value && !props.of.error.value);

// It may have been written in another way: as a number, or in small letters.
const find = (written: string): Edition | undefined =>
  all.value.find(({ key }) => key.toLowerCase() === written.toLowerCase()) ??
  all.value.find(({ number }) => String(number) === written);

const choice = computed({
  get: () => (chosen.value ? (find(chosen.value)?.key ?? chosen.value) : (all.value[0]?.key ?? "")),
  set: (key) => (chosen.value = key),
});
const options = computed(() => {
  const known = all.value.map(({ key, title }) => ({ value: key, name: title }));
  const other = { value: choice.value, name: choice.value || "The first in the image" };
  return known.some(({ value }) => value === choice.value) ? known : [...known, other];
});

const missing = computed(() => !reading.value && chosen.value !== "" && !find(chosen.value));
const help = computed(() => {
  if (reading.value) return "One of those in the image.";
  const many = all.value.length;
  const there = many === 1 ? "It is the only one in the image." : `These ${inWords(many)} are in the image.`;
  return all.value.some(({ title }) => title.includes("Server Core")) ? `${there} Server Core has no desktop.` : there;
});
</script>

<template>
  <SelectField
    v-if="reading || all.length"
    v-model="choice"
    label="Edition to install"
    :options="options"
    :help="help"
    :wrong="wrong || (missing ? 'The image has no such edition. Nothing is installed until you choose another.' : '')"
  />
  <BaseField
    v-else
    v-model="chosen"
    label="Edition to install"
    placeholder="1"
    help="Its number in the image. Without one it is the first."
    :wrong="wrong"
  />
</template>

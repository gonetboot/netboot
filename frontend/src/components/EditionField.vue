<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Edition } from "@/api/types";
import BaseField from "@/components/BaseField.vue";
import SelectField from "@/components/SelectField.vue";
import type { Load } from "@/composables/useLoad";
import { inWords } from "@/utils/words";

// Which of the systems in an image of Windows is installed, and the first one when nobody says. What has something above it
// that says so too can leave it to that (above): what the choice to do so is called, and what was chosen there. Where the
// image is not on this server nobody knows what is in it, and then it takes a number.
const props = defineProps<{ of: Load<Edition[]>; above?: { name: string; chose: string }; wrong?: string }>();
const chosen = defineModel<string>({ required: true });

const all = computed(() => props.of.data.value ?? []);
const reading = computed(() => !props.of.data.value && !props.of.error.value);

// It may have been written in another way: as a number, or in small letters.
const find = (written: string): Edition | undefined =>
  all.value.find(({ key }) => key.toLowerCase() === written.toLowerCase()) ??
  all.value.find(({ number }) => String(number) === written);

const first = computed(() => (props.above ? "" : (all.value[0]?.key ?? "")));
const choice = computed({
  get: () => (chosen.value ? (find(chosen.value)?.key ?? chosen.value) : first.value),
  set: (key) => (chosen.value = key),
});
const options = computed(() => {
  const above = props.above ? [{ value: "", name: props.above.name }] : [];
  const known = [...above, ...all.value.map(({ key, title }) => ({ value: key, name: title }))];
  const other = { value: choice.value, name: choice.value || "The first in the image" };
  return known.some(({ value }) => value === choice.value) ? known : [...known, other];
});

const installs = computed(() => chosen.value || (props.above?.chose ?? "")); // and otherwise the first
const missing = computed(() => !reading.value && installs.value !== "" && !find(installs.value));
const help = computed(() => {
  if (reading.value) return "One of those in the image.";
  const many = all.value.length;
  const above = props.above && !chosen.value ? `That is ${(find(installs.value) ?? all.value[0]!).title}. ` : "";
  const there = many === 1 ? "It is the only one in the image." : `These ${inWords(many)} are in the image.`;
  const core = all.value.some(({ title }) => title.includes("Server Core")) ? " Server Core has no desktop." : "";
  return above + there + core;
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
    :placeholder="above?.name ?? '1'"
    :help="above ? 'Its number in the image.' : 'Its number in the image. Without one it is the first.'"
    :wrong="wrong"
  />
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";

import FieldLine from "@/components/FieldLine.vue";
import type { Values } from "@/utils/values";

// Names and what each is, such as the variables that an answer file is given. Those that have a field of their own
// elsewhere are left out (without) and left alone. One without a name yet is there to be written, and is not told.
const props = defineProps<{ label: string; help?: string; wrong?: string; without?: string[]; adds?: string }>();
const values = defineModel<Values>({ required: true });

interface Row {
  key: number;
  name: string;
  value: string;
}
let made = 0;
const row = (name = "", value = ""): Row => ({ key: ++made, name, value });
const elsewhere = (name: string): boolean => props.without?.includes(name) ?? false;
const listed = (all: Values): Row[] =>
  Object.entries(all)
    .filter(([name]) => !elsewhere(name))
    .map(([name, value]) => row(name, value));

const rows = ref(listed(values.value));
const twice = computed(() => {
  const names = rows.value.map(({ name }) => name.trim()).filter(Boolean);
  return names.find((name, at) => names.indexOf(name) !== at);
});
const line = `${useId()}-line`;
const says = computed(() => props.wrong || (twice.value && `${twice.value} is there twice, and the last one counts.`));

// Whoever writes here must not lose the row they are in, so the rows are made anew only for values that are not theirs.
let told = "";
function tell(): void {
  const others = Object.entries(values.value).filter(([name]) => elsewhere(name));
  const mine = rows.value.filter(({ name }) => name.trim()).map(({ name, value }) => [name.trim(), value]);
  const all = Object.fromEntries([...others, ...mine]);
  told = JSON.stringify(all);
  values.value = all;
}
watch(values, (now) => {
  if (JSON.stringify(now) !== told) rows.value = listed(now);
  told = "";
});

const list = useTemplateRef<HTMLElement>("list");
async function add(): Promise<void> {
  rows.value.push(row());
  await nextTick();
  list.value?.querySelector<HTMLElement>(".nb-pair:last-child input")?.focus();
}
function drop(key: number): void {
  rows.value = rows.value.filter((one) => one.key !== key);
  tell();
}
</script>

<template>
  <fieldset :aria-describedby="says || help ? line : undefined">
    <legend class="form-label">{{ label }}</legend>
    <div v-if="rows.length" ref="list" class="nb-pairs">
      <div v-for="one in rows" :key="one.key" class="nb-pair">
        <input
          v-model="one.name"
          type="text"
          class="form-control"
          aria-label="Name"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
          @input="tell"
        />
        <textarea
          v-model="one.value"
          rows="1"
          class="form-control"
          :aria-label="one.name ? `Value of ${one.name}` : 'Its value'"
          autocapitalize="none"
          spellcheck="false"
          @input="tell"
        ></textarea>
        <button
          type="button"
          class="btn btn-soft btn-sm btn-round"
          :aria-label="`Take ${one.name || 'this one'} away`"
          @click="drop(one.key)"
        >
          <i class="bi bi-x-lg" aria-hidden="true"></i>
        </button>
      </div>
    </div>
    <button type="button" class="btn btn-soft btn-sm" @click="add">
      <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ adds ?? "Add one" }}
    </button>
    <FieldLine v-if="says || help" :id="line" :wrong="says" :help="help" />
  </fieldset>
</template>

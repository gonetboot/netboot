<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";

import FieldLine from "@/components/FieldLine.vue";
import { inPlace, type Row } from "@/utils/rows";
import { same } from "@/utils/same";
import { wrongWith, type Values } from "@/utils/values";

// Names and what each is, such as the variables that an answer file is given. Those that have a field of their own
// elsewhere are left out (without) and left alone, and what is wrong with one of them is said there. One without a name yet
// is there to be written, and is not told.
const props = defineProps<{
  label: string;
  help?: string;
  wrong?: string;
  without?: string[];
  adds?: string;
  long?: boolean; // the values are, as a path is, so a phone has each under its name
}>();
const values = defineModel<Values>({ required: true });

interface Pair extends Row {
  value: string;
}
let made = 0;
const row = (name = "", value = ""): Pair => ({ key: ++made, name, value });
const elsewhere = (name: string): boolean => props.without?.includes(name) ?? false;
const listed = (all: Values): Pair[] =>
  Object.entries(all)
    .filter(([name]) => !elsewhere(name))
    .map(([name, value]) => row(name, value));

const rows = ref(listed(values.value));
const twice = computed(() => {
  const names = rows.value.map(({ name }) => name).filter(Boolean);
  return names.find((name, at) => names.indexOf(name) !== at);
});
const line = `${useId()}-line`;
const wrong = computed(() => (props.without?.some((name) => wrongWith(name, props.wrong)) ? "" : props.wrong));
const own = computed(() => rows.value.find(({ name }) => elsewhere(name))?.name);
const says = computed(
  () =>
    wrong.value ||
    (own.value && `${own.value} has a field of its own on this page.`) ||
    (twice.value && `${twice.value} is there twice, and the last one counts.`),
);

// The server says what is wrong of one of them: it begins with its name, or has it or its value in quotes.
const isWrong = ({ name, value }: Pair): boolean =>
  [name, `“${name}”`, `“${value.trim()}”`].some((one) => one && wrong.value?.startsWith(`${one} `));

// Whoever writes here must not lose the row they are in, so what is changed elsewhere goes into the rows that there are.
let inRows = values.value;
function tell(): void {
  const others = Object.entries(values.value).filter(([name]) => elsewhere(name));
  const mine = rows.value.filter(({ name }) => name && !elsewhere(name)).map(({ name, value }) => [name, value]);
  inRows = Object.fromEntries([...others, ...mine]);
  values.value = inRows;
}
watch(values, (now) => {
  if (!same(now, inRows)) rows.value = inPlace(rows.value, listed(now), ({ name }) => !name || elsewhere(name));
  inRows = now;
});
watch(
  () => props.without?.join(),
  () => (rows.value = listed(values.value)),
);

const list = useTemplateRef<HTMLElement>("list");
const more = useTemplateRef<HTMLElement>("more");
async function add(): Promise<void> {
  rows.value.push(row());
  await nextTick();
  list.value?.querySelector<HTMLElement>(".nb-pair:last-child input")?.focus();
}
function drop(key: number): void {
  rows.value = rows.value.filter((one) => one.key !== key);
  tell();
  more.value?.focus(); // the button that was pressed goes with its row
}
</script>

<template>
  <fieldset :aria-describedby="says || help ? line : undefined">
    <legend class="form-label">{{ label }}</legend>
    <div v-if="rows.length" ref="list" class="nb-pairs" :class="{ 'nb-pairs-long': long }">
      <div v-for="one in rows" :key="one.key" class="nb-pair">
        <input
          v-model.trim="one.name"
          type="text"
          class="form-control"
          :class="{ 'is-invalid': isWrong(one) }"
          :aria-invalid="isWrong(one) || undefined"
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
          :class="{ 'is-invalid': isWrong(one) }"
          :aria-invalid="isWrong(one) || undefined"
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
    <button ref="more" type="button" class="btn btn-soft btn-sm" @click="add">
      <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ adds ?? "Add one" }}
    </button>
    <FieldLine v-if="says || help" :id="line" :wrong="says" :help="help" />
  </fieldset>
</template>

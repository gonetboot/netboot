<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Snippet } from "@/features/templates/api";
import type { Asked } from "@/features/templates/asked";
import SaidText from "@/features/templates/components/SaidText.vue";
import { includedBy, lineOf } from "@/features/templates/words";

// Snippets that run one after the other, each with what it does. Between them can be lines that somebody has written. The
// answer is what a file has there, line by line.
const props = defineProps<{ label: string; snippets: Snippet[]; wrong?: boolean; line?: string }>();
const value = defineModel<string>({ required: true });
const emit = defineEmits<{ ask: [about: Asked] }>();

interface Item {
  snippet: string; // or nothing, for lines of somebody's own
  words: string;
}
const items = computed(() => {
  const all: Item[] = [];
  for (const words of value.value.split("\n")) {
    const snippet = includedBy(words);
    const last = all.at(-1);
    if (!snippet && last && !last.snippet) last.words += `\n${words}`;
    else all.push({ snippet, words });
  }
  return all;
});
const put = (all: Item[]): void => void (value.value = all.map(({ words }) => words).join("\n"));

function up(i: number): void {
  const all = [...items.value];
  all.splice(i - 1, 0, ...all.splice(i, 1));
  put(all);
}
const without = (i: number): void => put(items.value.filter((_, at) => at !== i));
const write = (i: number, words: string): void =>
  put(items.value.map((item, at) => (at === i ? { ...item, words } : item)));

const others = computed(() =>
  props.snippets.filter(({ name }) => !items.value.some(({ snippet }) => snippet === name)),
);
function add(event: Event): void {
  const select = event.target as HTMLSelectElement;
  put([...items.value.filter(({ words }) => words), { snippet: select.value, words: lineOf(select.value) }]);
  select.value = "";
}

const about = (name: string): string => {
  const words = props.snippets.find((one) => one.name === name)?.comment ?? "";
  return words.split(/(?<=\.)\s/)[0]!;
};
const called = ({ snippet }: Item): string => snippet || "these lines";
</script>

<template>
  <div class="nb-runs" :class="{ 'is-invalid': wrong }" role="group" :aria-label="label" :aria-describedby="line">
    <ol>
      <li v-for="(item, i) in items" :key="item.snippet || i">
        <span>{{ i + 1 }}</span>
        <div v-if="item.snippet">
          <b>{{ item.snippet }}</b><SaidText :words="about(item.snippet)" @ask="(asked) => emit('ask', asked)" />
        </div>
        <textarea
          v-else
          class="form-control nb-mono"
          :value="item.words"
          :rows="item.words.split('\n').length"
          aria-label="Commands of your own"
          wrap="off"
          autocapitalize="none"
          spellcheck="false"
          @input="write(i, ($event.target as HTMLTextAreaElement).value)"
        ></textarea>
        <button
          v-if="i"
          type="button"
          class="nb-round"
          :aria-label="`Run ${called(item)} earlier`"
          title="Earlier"
          @click="up(i)"
        >
          <i class="bi bi-arrow-up" aria-hidden="true"></i>
        </button>
        <button
          type="button"
          class="nb-round"
          :aria-label="`Take ${called(item)} out`"
          title="Take it out"
          @click="without(i)"
        >
          <i class="bi bi-x-lg" aria-hidden="true"></i>
        </button>
      </li>
    </ol>
    <label v-if="others.length" class="nb-cut-more">
      <i class="bi bi-plus-lg" aria-hidden="true"></i>Add a snippet
      <select aria-label="Add a snippet" @change="add">
        <option value=""></option>
        <option v-for="{ name } in others" :key="name" :value="name">{{ name }}</option>
      </select>
    </label>
  </div>
</template>

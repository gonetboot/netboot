<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, useTemplateRef } from "vue";

import type { Named } from "@/api/types";
import { VARIABLES } from "@/content/variables";
import type { Snippet, Told } from "@/features/templates/api";
import type { Asked } from "@/features/templates/asked";
import SaidText from "@/features/templates/components/SaidText.vue";
import { otherwiseIn } from "@/features/templates/own";
import { included } from "@/features/templates/words";
import { pageOf } from "@/utils/pages";
import { sentence, some } from "@/utils/words";

// What stands behind a name in a file, beside where somebody pressed it. Of a value, what each machine has and where that
// is from, and what it is for one that has none. Of a snippet, what it does.
const props = defineProps<{
  told: Record<string, Told[]>;
  machines: Named[]; // that get the file
  snippets: Snippet[];
  text: string; // of the file
}>();
const asked = defineModel<Asked | undefined>({ required: true });
const box = useTemplateRef("box");

const snippet = computed(() => props.snippets.find(({ name }) => name === asked.value?.name));
const name = computed(() => asked.value!.name);
const about = computed(() => VARIABLES[name.value]);
const inFile = computed(() => otherwiseIn(props.text, name.value));
const otherwise = computed(() => inFile.value || about.value?.without || "nothing");

// ---- who has what

const FROM: Record<Told["from"], (told: Told) => string> = {
  machine: ({ machines }) => (machines.length === 1 ? "its own" : "their own"),
  group: ({ of }) => `from the group ${of}`,
  boot_entry: ({ of }) => `from ${of}`,
  server: () => "from the install defaults",
  netboot: () => "which Netboot knows",
};
const short = (value: string): string => {
  const line = value.replace(/\s+/g, " ").trim();
  return line.length > 46 ? `${line.slice(0, 20)}…${line.slice(-18)}` : line;
};
const rows = computed(() =>
  (props.told[name.value] ?? []).map((one) => ({
    value: one.hidden ? "Only operators may read it" : short(one.value) || "nothing",
    whose: `${some(one.machines)}, ${FROM[one.from](one)}`,
  })),
);
const others = computed(() => {
  const all = props.told[name.value] ?? [];
  const without = props.machines.filter((machine) => !all.some(({ machines }) => machines.includes(machine.name)));
  return {
    names: some(without.map((machine) => machine.name)),
    have: without.length === 1 ? "has its" : "have their",
    known: all.some(({ from }) => from === "netboot"),
  };
});

// ---- where it stands

const WIDE = 380;
const HIGH = 300;
const place = computed(() => {
  const { left, top, bottom } = asked.value!.at;
  const wide = Math.min(WIDE, window.innerWidth - 24);
  const at = { left: `${Math.max(12, Math.min(left, window.innerWidth - wide - 12))}px`, width: `${wide}px` };
  const below = bottom + HIGH < window.innerHeight || top < HIGH;
  return below ? { ...at, top: `${bottom + 8}px` } : { ...at, bottom: `${window.innerHeight - top + 8}px` };
});

// It goes as soon as somebody does something else.
function away({ target }: Event): void {
  if (!box.value?.contains(target as Node)) asked.value = undefined;
}
function key(event: KeyboardEvent): void {
  if (event.key === "Escape") asked.value = undefined;
}
onMounted(() => {
  document.addEventListener("mousedown", away, true);
  document.addEventListener("scroll", away, true);
  document.addEventListener("keydown", key);
});
onBeforeUnmount(() => {
  document.removeEventListener("mousedown", away, true);
  document.removeEventListener("scroll", away, true);
  document.removeEventListener("keydown", key);
});
</script>

<template>
  <div v-if="asked" ref="box" class="nb-asked" role="dialog" :aria-label="name" :style="place">
    <template v-if="asked.snippet">
      <h2><i class="bi bi-puzzle" aria-hidden="true"></i>{{ name }}</h2>
      <template v-if="snippet">
        <p v-if="snippet.comment">{{ sentence(snippet.comment) }}</p>
        <p>
          {{ included(snippet) }}. <RouterLink class="nb-link" :to="pageOf('snippet', snippet)">Open it</RouterLink>
        </p>
      </template>
      <p v-else>There is no snippet of that name.</p>
    </template>
    <template v-else>
      <h2>{{ about?.what ?? name }}</h2>
      <p>
        Comes from the machine, as <code>{{ name }}</code>.
      </p>
      <ul v-if="rows.length || others.names">
        <li v-for="row in rows" :key="row.whose">
          <b>{{ row.value }}</b><small>{{ row.whose }}</small>
        </li>
        <li v-if="others.names && !others.known" class="nb-asked-none">
          <b>{{ otherwise }}</b><small
            >{{ others.names }}, {{ inFile === undefined ? "because nobody has said" : "as this file says" }}</small
          >
        </li>
      </ul>
      <p v-if="others.known && others.names">{{ others.names }} {{ others.have }} own too.</p>
      <p v-else-if="!others.names && about?.without">For a machine that has none: {{ otherwise }}.</p>
      <p v-if="asked.with.length">
        It goes together with
        <SaidText
          :words="asked.with.map((one) => `\`${one}\``).join(', ')"
          @ask="(now) => (asked = { ...now, at: asked!.at })"
        />.
      </p>
    </template>
  </div>
</template>

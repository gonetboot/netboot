<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, onScopeDispose, ref, useId, useTemplateRef } from "vue";
import { useRouter } from "vue-router";

import { search } from "@/api/search";
import SearchHit from "@/components/SearchHit.vue";
import { useLoad } from "@/composables/useLoad";
import { useMenu } from "@/composables/useMenu";
import { partsOf } from "@/utils/search";

// The one search, which is in the head of a page. It finds a machine by a part of its name, its MAC or its address, and
// everything else by its name, and answers under the field as somebody writes. The / key goes to it, and the arrows and
// Enter to what it finds.
const PAUSE_MS = 120;

const id = useId();
const router = useRouter();
const { settings } = useMenu();
const root = useTemplateRef<HTMLElement>("root");
const field = useTemplateRef<HTMLInputElement>("field");

const written = ref("");
const words = computed(() => written.value.trim());
const open = ref(false);

const answer = useLoad(async () => {
  const of = words.value;
  const pages = settings.value.flatMap(({ parts }) => parts);
  return { of, parts: of ? partsOf(await search(of), pages, of) : [] };
});
const found = computed(() => answer.data.value ?? { of: "", parts: [] });
const hits = computed(() => found.value.parts.flatMap(({ hits: some }) => some));
const shown = computed(() => open.value && !!words.value && (!!found.value.of || !!answer.error.value));
const said = computed(() => {
  if (!shown.value || answer.error.value) return "";
  const count = found.value.parts.reduce((sum, part) => sum + part.count, 0);
  return count ? `${count.toLocaleString("en-US")} found` : `Nothing is called “${found.value.of}”`;
});

// Which of them the arrows are at, and whether that is gone to as soon as there is an answer.
const at = ref(0);
const marked = computed(() => hits.value[at.value]);
let going = false;

let timer = 0;
onScopeDispose(() => window.clearTimeout(timer));
async function look(): Promise<void> {
  window.clearTimeout(timer);
  await answer.load();
  if (going && found.value.of === words.value) go();
}
function wait(): void {
  open.value = true;
  at.value = 0;
  going = false;
  window.clearTimeout(timer);
  timer = window.setTimeout(look, words.value ? PAUSE_MS : 0);
}

function go(): void {
  going = found.value.of !== words.value;
  if (going) void look();
  else if (marked.value) {
    void router.push(marked.value.to);
    clear();
  }
}
function clear(): void {
  written.value = "";
  wait();
  open.value = false;
}

async function move(by: number): Promise<void> {
  at.value = (at.value + by + hits.value.length) % Math.max(hits.value.length, 1);
  await nextTick();
  root.value?.querySelector("[aria-selected=true]")?.scrollIntoView({ block: "nearest" });
}
function escape(): void {
  if (shown.value) open.value = false;
  else clear();
}
function press(event: KeyboardEvent): void {
  if (event.isComposing) return;
  const does = {
    ArrowDown: () => (shown.value ? move(1) : (open.value = true)),
    ArrowUp: () => (shown.value ? move(-1) : (open.value = true)),
    Enter: go,
    Escape: escape,
  }[event.key];
  if (!does) return;
  event.preventDefault();
  void does();
}

// One that is opened in another tab leaves everything here as it is.
function pressed(event: MouseEvent): void {
  if (!event.metaKey && !event.ctrlKey && !event.shiftKey) clear();
}
function leave(event: FocusEvent): void {
  if (!root.value?.contains(event.relatedTarget as Node | null)) open.value = false;
}

// Whoever writes something else means a slash by it, and a window keeps everybody in it.
function jump(event: KeyboardEvent): void {
  const writes = (event.target as Element).closest?.("input, textarea, select, [contenteditable]");
  const other = event.ctrlKey || event.metaKey || event.altKey || document.querySelector("dialog[open]");
  if (event.key !== "/" || writes || other) return;
  event.preventDefault();
  field.value?.focus();
}
document.addEventListener("keydown", jump);
onScopeDispose(() => document.removeEventListener("keydown", jump));
</script>

<template>
  <div ref="root" class="nb-find nb-search" role="search" @focusout="leave">
    <i class="bi bi-search" aria-hidden="true"></i>
    <input
      ref="field"
      v-model="written"
      type="text"
      role="combobox"
      aria-label="Find a machine, or anything else by its name"
      aria-autocomplete="list"
      :aria-controls="shown ? `${id}-found` : undefined"
      :aria-expanded="shown && hits.length > 0"
      :aria-activedescendant="shown && marked ? `${id}-${marked.key}` : undefined"
      placeholder="Name, MAC or address"
      inputmode="search"
      enterkeyhint="go"
      autocomplete="off"
      autocapitalize="none"
      spellcheck="false"
      @input="wait"
      @focus="open = true"
      @click="open = true"
      @keydown="press"
    />
    <button v-if="written" type="button" aria-label="Clear" title="Clear" @mousedown.prevent @click="clear">
      <i class="bi bi-x-lg" aria-hidden="true"></i>
    </button>
    <kbd v-else aria-hidden="true">/</kbd>
    <p class="visually-hidden" role="status">{{ said }}</p>
    <div v-if="shown" class="nb-answer" @mousedown.prevent>
      <div v-if="answer.error.value" class="nb-row" role="alert">
        <div class="nb-row-words"><b>That could not be looked for</b>{{ answer.error.value }}</div>
      </div>
      <div v-else-if="!hits.length" class="nb-row">
        <div class="nb-row-words">
          <b>Nothing is called “{{ found.of }}”</b>A machine is found by its name, its MAC or its address.
        </div>
      </div>
      <div :id="`${id}-found`" role="listbox" aria-label="What was found">
        <div v-for="part in found.parts" :key="part.key" role="group" :aria-labelledby="`${id}-${part.key}`">
          <div :id="`${id}-${part.key}`" class="nb-answer-of">{{ part.title }}</div>
          <RouterLink
            v-for="hit in part.hits"
            :id="`${id}-${hit.key}`"
            :key="hit.key"
            class="nb-row"
            role="option"
            tabindex="-1"
            :aria-selected="hit === marked"
            :to="hit.to"
            @pointermove="at = hits.indexOf(hit)"
            @click="pressed"
          >
            <SearchHit :hit="hit" :words="found.of" />
          </RouterLink>
        </div>
      </div>
    </div>
  </div>
</template>

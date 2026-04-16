<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseNote from "@/components/BaseNote.vue";
import FindField from "@/components/FindField.vue";
import type { Load } from "@/composables/useLoad";
import type { Directive, FormatInFull, Reading, Snippet } from "@/features/templates/api";
import DirectiveItem from "@/features/templates/components/DirectiveItem.vue";
import PartItem from "@/features/templates/components/PartItem.vue";
import type { Placing } from "@/features/templates/composables/usePlacing";
import { includesIn } from "@/features/templates/words";
import { slug } from "@/utils/slug";

// All that a file of its format can say, in parts, and where it says it. The last part are the snippets that it can
// include. One part is open at a time, or all of them while somebody looks for something.
const props = defineProps<{
  format: Load<FormatInFull>;
  snippets: Snippet[];
  lines?: Reading["lines"];
  may: boolean;
  placing: Placing;
}>();
const emit = defineEmits<{ goTo: [line: number, keyboard: boolean]; include: [snippet: string] }>();

const looked = ref("");
const finds = (...words: string[]): boolean => {
  const all = words.join(" ").toLowerCase();
  return looked.value
    .toLowerCase()
    .split(/\s+/)
    .every((word) => all.includes(word));
};
const lineOf = ({ id }: Directive): number | undefined => props.lines?.[id]?.[0];

const sections = computed(() => props.format.data.value?.sections ?? []);
const parts = computed(() =>
  sections.value
    .map(({ id, label, directives }) => ({
      id,
      label,
      has: `${directives.filter(lineOf).length} of ${directives.length}`,
      shown: directives.filter((directive) => finds(directive.label, directive.description)),
    }))
    .filter(({ shown }) => shown.length),
);
const pieces = computed(() => props.snippets.filter(({ name, comment }) => finds(name, comment)));
const included = computed(() => includesIn(props.placing.text()));

// ---- what is open

const SNIPPETS = "snippets";
const chosen = ref<string>(); // nothing until somebody has, and "" for none
const open = computed(() => chosen.value ?? sections.value[0]?.id ?? SNIPPETS);
const isOpen = (part: string): boolean => looked.value !== "" || open.value === part;
function toggle(part: string): void {
  chosen.value = isOpen(part) && !looked.value ? "" : part;
  looked.value = "";
}

const item = ref(""); // of a part
const toggleItem = (id: string, now: boolean): void => void (item.value = now ? id : "");
</script>

<template>
  <BaseNote v-if="format.error.value" tone="danger" role="alert">{{ format.error.value }}</BaseNote>
  <template v-else-if="format.data.value">
    <FindField v-model="looked" label="Find a setting" placeholder="Find a setting" />
    <div class="nb-parts">
      <p v-if="!sections.length" class="nb-beside-say">
        Netboot does not know what a file like this can say, so there are only snippets to put into it.
      </p>
      <template v-for="part in parts" :key="part.id">
        <button type="button" class="nb-part" :aria-expanded="isOpen(part.id)" @click="toggle(part.id)">
          <i class="bi bi-chevron-right" aria-hidden="true"></i>{{ part.label }}<span>{{ part.has }}</span>
        </button>
        <ul v-if="isOpen(part.id)" class="nb-items">
          <DirectiveItem
            v-for="directive in part.shown"
            :key="directive.id"
            :directive="directive"
            :line="lineOf(directive)"
            :may="may"
            :placing="placing"
            :open="item === directive.id"
            @update:open="(now) => toggleItem(directive.id, now)"
            @go-to="(line, keyboard) => emit('goTo', line, keyboard)"
          />
        </ul>
      </template>
      <template v-if="pieces.length">
        <button type="button" class="nb-part" :aria-expanded="isOpen(SNIPPETS)" @click="toggle(SNIPPETS)">
          <i class="bi bi-chevron-right" aria-hidden="true"></i>Snippets<span>{{ snippets.length }}</span>
        </button>
        <p v-if="isOpen(SNIPPETS) && may" class="nb-beside-say">Each goes in where the cursor is.</p>
        <ul v-if="isOpen(SNIPPETS)" class="nb-items">
          <PartItem
            v-for="snippet in pieces"
            :key="snippet.id"
            :name="snippet.name"
            :about="snippet.comment"
            :line="included.get(slug(snippet.name))"
            :act="may ? 'Include' : undefined"
            :open="item === snippet.name"
            @update:open="(now) => toggleItem(snippet.name, now)"
            @act="emit('include', snippet.name)"
            @go-to="(line, keyboard) => emit('goTo', line, keyboard)"
          />
        </ul>
      </template>
      <p v-if="looked && !parts.length && !pieces.length" class="nb-beside-say" role="status">
        Nothing here is about “{{ looked }}”.
      </p>
    </div>
  </template>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";

import BaseSquare from "@/components/BaseSquare.vue";
import { find, type Hit } from "@/features/templates/find";

// One field for all that a file can say: what is in it already is gone to, and what is not is added. It opens with the
// whole list, part by part.
const props = defineProps<{ hits: Hit[]; label: string }>();
const emit = defineEmits<{ pick: [hit: Hit] }>();

const words = ref("");
const open = ref(false);
const at = ref(0);
const found = computed(() => find(props.hits, words.value));
const list = useTemplateRef("list");
const id = useId();

watch(words, () => (at.value = 0));
async function go(by: number): Promise<void> {
  open.value = true;
  if (!found.value.length) return;
  at.value = (at.value + by + found.value.length) % found.value.length;
  await nextTick();
  list.value?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" });
}
function pick(hit?: Hit): void {
  if (!open.value || !hit) return;
  words.value = "";
  open.value = false;
  emit("pick", hit);
}
function leave(event: FocusEvent): void {
  if (!(event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null)) open.value = false;
}
</script>

<template>
  <div class="nb-finder" @focusout="leave">
    <div class="nb-find">
      <i class="bi bi-search" aria-hidden="true"></i>
      <input
        v-model="words"
        type="text"
        role="combobox"
        aria-autocomplete="list"
        :aria-expanded="open && !!found.length"
        :aria-controls="id"
        :aria-activedescendant="open && found.length ? `${id}-${at}` : undefined"
        :aria-label="label"
        :placeholder="label"
        autocomplete="off"
        autocapitalize="none"
        spellcheck="false"
        @focus="open = true"
        @click="open = true"
        @input="open = true"
        @keydown.down.prevent="go(1)"
        @keydown.up.prevent="go(-1)"
        @keydown.enter.prevent="pick(found[at])"
        @keydown.esc="open = false"
      />
    </div>
    <p v-if="open && !found.length" class="nb-hits" role="status">Nothing here is about “{{ words.trim() }}”.</p>
    <div v-else-if="open" :id="id" ref="list" class="nb-hits" role="listbox" :aria-label="label">
      <template v-for="(hit, i) in found" :key="hit.key">
        <p v-if="!words.trim() && hit.part !== found[i - 1]?.part" role="presentation">{{ hit.part }}</p>
        <button
          :id="`${id}-${i}`"
          type="button"
          role="option"
          tabindex="-1"
          :aria-selected="i === at"
          @mousemove="at = i"
          @mousedown.prevent
          @click="pick(hit)"
        >
          <BaseSquare :icon="hit.look.icon" :colour="hit.look.colour" />
          <span>
            <b>{{ hit.name }}</b>
            <small>{{ hit.about }}</small>
          </span>
          <em v-if="hit.line">line {{ hit.line }}</em>
          <em v-else class="nb-hit-new"><i class="bi bi-plus-lg" aria-hidden="true"></i>Add</em>
        </button>
      </template>
    </div>
  </div>
</template>

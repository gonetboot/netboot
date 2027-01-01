<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import { names } from "@/features/templates/settings";

// Several names, such as packages: each can be taken away, and what is written becomes one more. The answer has one to a
// line.
const props = defineProps<{ id: string; label: string; commas: boolean; wrong?: boolean; line?: string }>(); // commas: one may have some
const value = defineModel<string>({ required: true });

const all = computed(() => names(value.value));
const next = ref("");

function add(): void {
  const more = next.value.split(props.commas ? /\s+/ : /[\s,]+/).filter((name) => name && !all.value.includes(name));
  next.value = "";
  if (more.length) value.value = [...all.value, ...new Set(more)].join("\n");
}
const without = (i: number): void => void (value.value = all.value.filter((_, at) => at !== i).join("\n"));
// The key that saves takes along what somebody is still writing.
const saves = ({ key, ctrlKey, metaKey }: KeyboardEvent): boolean => key === "s" && (ctrlKey || metaKey);
</script>

<template>
  <div class="nb-words" :class="{ 'is-invalid': wrong }">
    <span v-for="(name, i) in all" :key="name">
      {{ name
      }}<button type="button" :aria-label="`Take ${name} out`" @click="without(i)">
        <i class="bi bi-x" aria-hidden="true"></i>
      </button>
    </span>
    <input
      :id="id"
      v-model="next"
      type="text"
      :aria-label="`${label}: one more`"
      :aria-invalid="wrong || undefined"
      :aria-describedby="line"
      placeholder="One more"
      autocomplete="off"
      autocapitalize="none"
      spellcheck="false"
      @keydown.enter.prevent="add"
      @keydown.space.prevent="add"
      @keydown="(event) => saves(event) && add()"
      @keydown.backspace="next || without(all.length - 1)"
      @blur="add"
    />
  </div>
</template>

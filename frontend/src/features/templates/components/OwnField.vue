<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Own } from "@/features/templates/api";
import { readOwn, writeOwn } from "@/features/templates/own";

// A value that each machine can have its own of: who has it, and what it is for the others.
const props = defineProps<{ id: string; label: string; own: Own; empty: string; wrong?: boolean; line?: string }>();
const value = defineModel<string>({ required: true });

const answer = computed(() => readOwn(props.own, value.value));
const who = computed({
  get: () => (answer.value.own ? "own" : "all"),
  set: (now) => (value.value = writeOwn(props.own, { ...answer.value, own: now === "own" })),
});
const others = computed({
  get: () => answer.value.others,
  set: (now) => (value.value = writeOwn(props.own, { ...answer.value, others: now })),
});
</script>

<template>
  <div class="nb-by" :class="{ 'nb-by-own': answer.own, 'is-invalid': wrong }">
    <span>
      <select :id="own.alone && answer.own ? id : undefined" v-model="who" :aria-label="`Who has this: ${label}`">
        <option value="own">{{ own.alone ? "Per machine" : "Per machine, else" }}</option>
        <option value="all">Same for all</option>
      </select>
      <i class="bi bi-chevron-down" aria-hidden="true"></i>
    </span>
    <p v-if="own.alone && answer.own">{{ empty }}</p>
    <input
      v-else
      :id="id"
      v-model="others"
      type="text"
      :placeholder="empty || 'Nothing'"
      :aria-invalid="wrong || undefined"
      :aria-describedby="line"
      autocomplete="off"
      autocapitalize="none"
      spellcheck="false"
    />
  </div>
</template>

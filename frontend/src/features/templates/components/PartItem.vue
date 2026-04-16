<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useTemplateRef } from "vue";

import { useKeptFocus } from "@/features/templates/composables/useKeptFocus";

// Something that a file can have in it: on which line it has it, or else a button that puts it there, for whoever may. It
// opens to all that there is to say about it, and to what goes into the slot.
defineProps<{ name: string; about: string; line?: number; act?: string }>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ act: []; goTo: [line: number, keyboard: boolean] }>();

const item = useTemplateRef("item");
useKeptFocus(
  () => item.value,
  () => item.value?.querySelector(open.value ? ".nb-item-form :is(input, select, .btn)" : ".nb-to-line, .btn"),
);
</script>

<template>
  <li ref="item" :class="{ 'nb-item-open': open }">
    <span class="nb-disc" :class="line ? 'nb-disc-ok' : 'nb-disc-todo'" aria-hidden="true">
      <i v-if="line" class="bi bi-check-lg"></i>
    </span>
    <button type="button" class="nb-item-words" :aria-expanded="open" @click="open = !open">
      <b>{{ name }}</b>
      <small>{{ about }}</small>
    </button>
    <button v-if="line" type="button" class="nb-to-line" @click="emit('goTo', line, $event.detail === 0)">
      Line {{ line }}
    </button>
    <button
      v-else-if="act && !open"
      type="button"
      class="btn btn-sm btn-soft"
      :aria-label="`${act} ${name}`"
      @click="emit('act')"
    >
      {{ act }}
    </button>
    <div v-if="open && $slots.default" class="nb-item-form"><slot /></div>
  </li>
</template>

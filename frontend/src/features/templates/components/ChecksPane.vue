<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useTemplateRef } from "vue";

import BaseNote from "@/components/BaseNote.vue";
import { useKeptFocus } from "@/features/templates/composables/useKeptFocus";
import type { Problem } from "@/features/templates/api";

// What an installer would trip over in a file: each with the line that it is on, or with a button that puts it right.
defineProps<{
  problems?: Problem[]; // nothing until somebody has looked
  error: string;
  known: boolean; // Netboot knows what a file of this format can say
  may: boolean;
}>();
const emit = defineEmits<{ goTo: [line: number, keyboard: boolean]; mend: [directive: string] }>();

const pane = useTemplateRef("pane");
useKeptFocus(
  () => pane.value,
  () => pane.value?.querySelector<HTMLElement>("button") ?? pane.value,
);
</script>

<template>
  <div ref="pane" class="nb-parts" tabindex="-1" role="region" aria-label="Checks">
    <BaseNote v-if="error" tone="danger" role="alert">{{ error }}</BaseNote>
    <p v-else-if="!problems" class="nb-beside-say" role="status">Looking through the file</p>
    <template v-else-if="problems.length">
      <ul class="nb-items nb-found">
        <li v-for="(problem, i) in problems" :key="i">
          <span class="nb-disc" :class="problem.stops ? 'nb-disc-bad' : 'nb-disc-warn'" aria-hidden="true">
            <i class="bi bi-exclamation-lg"></i>
          </span>
          <div class="nb-item-words">
            <b>{{ problem.title }}</b>
            <small>{{ problem.more }}</small>
          </div>
          <button
            v-if="problem.line"
            type="button"
            class="nb-to-line"
            @click="emit('goTo', problem.line, $event.detail === 0)"
          >
            Line {{ problem.line }}
          </button>
          <button
            v-else-if="problem.mend && may"
            type="button"
            class="btn btn-sm btn-soft"
            @click="emit('mend', problem.mend)"
          >
            Add
          </button>
        </li>
      </ul>
      <BaseNote icon="info-circle">
        An installer never checks its answer file. This is the only place it is read back before a machine is.
      </BaseNote>
    </template>
    <template v-else>
      <BaseNote tone="success" icon="check-circle-fill">No problems</BaseNote>
      <p class="nb-beside-say">
        {{
          known
            ? "An installer never checks its answer file, so this is the only place it is read back."
            : "Netboot does not know what a file like this can say. It has only looked at the Jinja in it."
        }}
      </p>
    </template>
  </div>
</template>

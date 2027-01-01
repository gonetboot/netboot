<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
export interface Step {
  words: string;
  state: "done" | "bad" | "unknown" | "now" | "todo";
  when?: string;
  more?: string; // smaller, beneath
}
</script>

<script setup lang="ts" generic="S extends Step">
// What comes after what, and how far it has come. The slot is for words that have more in them than text.
defineProps<{ steps: S[] }>();

const PICTURES = {
  done: { icon: "check-lg", disc: "ok", says: "Done:" },
  bad: { icon: "x-lg", disc: "bad", says: "Failed:" },
  unknown: { icon: "question-lg", disc: "warn", says: "" },
  now: { icon: "arrow-down-short", disc: "now", says: "Now:" },
  todo: { icon: "dot", disc: "todo", says: "" },
};
</script>

<template>
  <ol class="nb-steps">
    <li v-for="step in steps" :key="step.words" :class="`nb-step-${step.state}`">
      <span class="nb-disc" :class="`nb-disc-${PICTURES[step.state].disc}`" aria-hidden="true">
        <i class="bi" :class="`bi-${PICTURES[step.state].icon}`"></i>
      </span>
      <span>
        <span class="visually-hidden">{{ PICTURES[step.state].says }}</span>
        {{ " " }}
        <slot :step="step">{{ step.words }}</slot>
      </span>
      <time v-if="step.when">{{ step.when }}</time>
      <small v-if="step.more">{{ step.more }}</small>
    </li>
  </ol>
</template>

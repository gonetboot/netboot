<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
export interface Step {
  words: string;
  state: "done" | "bad" | "now" | "todo";
  when?: string;
  more?: string; // smaller, beneath
}
</script>

<script setup lang="ts">
// What comes after what, and how far it has come.
defineProps<{ steps: Step[] }>();

const PICTURES = {
  done: { icon: "check-lg", disc: "ok", says: "Done:" },
  bad: { icon: "x-lg", disc: "bad", says: "Failed:" },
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
        {{ step.words }}
      </span>
      <time v-if="step.when">{{ step.when }}</time>
      <small v-if="step.more">{{ step.more }}</small>
    </li>
  </ol>
</template>

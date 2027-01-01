<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";

import BaseNote from "@/components/BaseNote.vue";
import BaseSquare from "@/components/BaseSquare.vue";
import { lookOfSection } from "@/content/sections";
import { previewTemplate, readText, type TemplateInFull } from "@/features/templates/api";
import type { Asked } from "@/features/templates/asked";
import SentLine from "@/features/templates/components/SentLine.vue";
import { useWhileWriting } from "@/features/templates/composables/useWhileWriting";
import type { Written } from "@/features/templates/composables/useWriting";
import { sentParts, type SentRun } from "@/features/templates/sent";
import { count } from "@/utils/words";

// The file as it stands in the editor, as a machine would be sent it: one that gets it, or one that is made up (0). What
// was filled in is marked.
const props = defineProps<{ template: TemplateInFull; written: Written; machine: number }>();
const emit = defineEmits<{ ask: [about: Asked]; goTo: [line: number] }>();

const { answer, error, ask } = useWhileWriting(
  [() => props.written.body, () => props.written.format],
  async (signal) => {
    const whose = props.machine;
    const { body, format } = props.written;
    const sent = await previewTemplate(props.template.id, { body, format }, whose || undefined, signal);
    const read = sent.error ? { parts: [], notes: [] } : await readText(format, sent.text, signal);
    return { ...sent, whose, parts: sentParts(sent.text, sent.filled, format, read) };
  },
);

// Once another machine is picked, what is there is not for that one.
const waits = computed(() => answer.value?.whose !== props.machine);
watch(
  () => props.machine,
  () => {
    error.value = "";
    void ask();
  },
);

const name = computed(() => props.template.written_for.find(({ id }) => id === props.machine)?.name);
const parts = computed(() => (waits.value || error.value ? [] : (answer.value?.parts ?? [])));
defineExpose({ parts, text: computed(() => (waits.value || error.value ? "" : (answer.value?.text ?? ""))) });

// ---- what is long is only begun, until somebody wants all of it

const MANY = 12; // lines of a snippet
const whole = ref<number[]>([]); // the lines that somebody has opened
const isWhole = ({ line }: SentRun): boolean => whole.value.includes(line);
const isMany = ({ snippet, lines }: SentRun): boolean => !!snippet && lines.length > MANY;
const shown = (run: SentRun): SentRun["lines"] => (isMany(run) && !isWhole(run) ? run.lines.slice(0, 3) : run.lines);
function toggle({ line }: SentRun): void {
  whole.value = whole.value.includes(line) ? whole.value.filter((one) => one !== line) : [...whole.value, line];
}
const more = (run: SentRun): string => {
  if (isWhole(run)) return "Show less of it";
  if (isMany(run)) return `${count(run.lines.length, "line")} of ${run.snippet}. Show all of them`;
  return `One line of ${run.letters.toLocaleString("en-US")} characters. Show all of it`;
};
</script>

<template>
  <div class="nb-stack">
    <BaseNote v-if="error" tone="danger" role="alert">{{ error }}</BaseNote>
    <p v-else-if="!answer || waits" class="nb-cut-told nb-ghosts" role="status">Filling it in</p>
    <BaseNote v-else-if="answer.error" tone="warning">
      {{ answer.error }}
      <template v-if="answer.snippet">
        That is in the snippet “{{ answer.snippet }}”<template v-if="answer.line">, on line {{ answer.line }}</template
        >.
      </template>
      <template v-if="answer.line && !answer.snippet" #end>
        <button type="button" class="btn btn-sm btn-tile" @click="emit('goTo', answer.line)">
          Line {{ answer.line }}
        </button>
      </template>
    </BaseNote>
    <template v-else>
      <p class="nb-cut-told">
        This is what {{ name ?? "a machine that is made up" }} is sent, without the notes. What was filled in for it is
        marked. Press one to see where it comes from.
      </p>
      <section v-for="part in parts" :key="part.key" class="card nb-cut-sent" :data-part="part.key">
        <header class="nb-cut-head">
          <BaseSquare v-bind="lookOfSection(written.format, part.section)" />
          <h2>{{ part.title }}</h2>
        </header>
        <template v-for="run in part.runs" :key="run.line">
          <ol :class="{ 'nb-cut-long': run.letters && !isWhole(run) }">
            <li v-for="(pieces, i) in shown(run)" :key="i">
              <SentLine :pieces="pieces" @ask="(about) => emit('ask', about)" />
            </li>
          </ol>
          <button v-if="isMany(run) || run.letters" type="button" class="nb-cut-more" @click="toggle(run)">
            {{ more(run) }}
          </button>
        </template>
      </section>
    </template>
  </div>
</template>

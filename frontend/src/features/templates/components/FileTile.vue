<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from "vue";

import { useNow } from "@/composables/useNow";
import { writtenIn } from "@/content/formats";
import type { Edit, Kind, Problem } from "@/features/templates/api";
import CodeEditor from "@/features/templates/components/CodeEditor.vue";
import { useWrapping } from "@/features/templates/composables/useWrapping";
import type { Writing } from "@/features/templates/composables/useWriting";
import { paintedAs } from "@/features/templates/words";
import { ago } from "@/utils/time";
import { count } from "@/utils/words";

// The file itself, and at its foot how it is doing.
const props = defineProps<{
  kind: Kind;
  writing: Writing;
  savedAt: string;
  problems?: Problem[]; // nothing until somebody has looked
  fixed: boolean; // whoever reads it may not change it
}>();
const emit = defineEmits<{ problems: [] }>();
const { draft, changed, lines } = props.writing;

const painted = computed(() => paintedAs(props.kind, draft.value.format, draft.value.body));

const MOST = 2_000; // lines. With more that are new, a colour on each says nothing any more
const news = computed(() => (lines.value.lines.length > MOST ? [] : lines.value.lines));
const wrong = computed(() => [
  ...new Set((props.problems ?? []).flatMap(({ line, also }) => [line, also]).filter((line) => line > 0)),
]);

const editor = useTemplateRef("editor");
const told = ref(""); // to whoever cannot see it go in
function put(edit: Edit): void {
  editor.value?.put(edit);
  told.value = `It is on line ${edit.found} now.`;
}
defineExpose({
  put,
  insert: (words: string) => editor.value?.insert(words),
  goTo: (line: number, keyboard: boolean) => editor.value?.goTo(line, keyboard),
  show: (line: number) => editor.value?.show(line),
});

// ---- the foot

const at = ref({ line: 1, column: 1 });
const wraps = useWrapping();
const now = useNow();
const saved = computed(() => (changed.value ? "Not saved yet" : `Saved ${ago(new Date(props.savedAt), now.value)}`));
</script>

<template>
  <section class="card nb-file" aria-label="The file">
    <CodeEditor
      ref="editor"
      v-model="draft.body"
      label="What is in the file"
      :format="painted"
      :fixed="fixed"
      :wraps="wraps"
      :changed="news"
      :wrong="wrong"
      @at="(line, column) => (at = { line, column })"
    />
    <p class="visually-hidden" role="status">{{ told }}</p>
    <footer>
      <span>{{ writtenIn(draft.format) }}</span>
      <span class="nb-file-at">Line {{ at.line }}, column {{ at.column }}</span>
      <button
        type="button"
        class="nb-file-wraps"
        :title="wraps ? 'A long line goes on in the next one' : 'A long line goes on to the right'"
        @click="wraps = !wraps"
      >
        {{ wraps ? "Wrapping" : "Not wrapping" }}
      </button>
      <button v-if="problems?.length" type="button" class="nb-file-bad" @click="emit('problems')">
        <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>{{ count(problems.length, "problem") }}
      </button>
      <button v-else-if="problems && kind === 'template'" type="button" class="nb-file-ok" @click="emit('problems')">
        <i class="bi bi-check-circle-fill" aria-hidden="true"></i>No problems
      </button>
      <!-- Beside a snippet there is more to read about this only when there are some. -->
      <span v-else-if="problems" class="nb-file-ok">
        <i class="bi bi-check-circle-fill" aria-hidden="true"></i>No problems
      </span>
      <span>{{ saved }}</span>
    </footer>
  </section>
</template>

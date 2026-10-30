<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { Compartment, type EditorState, type Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { onMounted, useTemplateRef, watch } from "vue";

import type { SnippetFormat } from "@/content/formats";
import { useEditor } from "@/features/templates/composables/useEditor";
import { numbered } from "@/features/templates/editor";

// The text of a file, to be written in, or only to be read (fixed). The lines that somebody has changed are marked, and
// those that something is wrong with.
const props = defineProps<{
  label: string;
  format: SnippetFormat;
  fixed: boolean;
  wraps: boolean; // long lines go on in the next one
  changed: number[];
  wrong: number[];
}>();
const text = defineModel<string>({ required: true });
const emit = defineEmits<{ at: [line: number, column: number] }>(); // where the cursor is

const wrapping = new Compartment();
const asWraps = (): Extension => (props.wraps ? EditorView.lineWrapping : []);

const host = useTemplateRef<HTMLElement>("host");
const { id, view, change, startOf } = useEditor(host, text, () => props, [
  numbered,
  wrapping.of(asWraps()),
  EditorView.updateListener.of(({ docChanged, selectionSet, state }) => {
    if (docChanged || selectionSet) tellWhere(state);
  }),
]);
onMounted(() => tellWhere(view().state));
watch(
  () => props.wraps,
  () => change({ effects: wrapping.reconfigure(asWraps()) }),
);

function tellWhere({ doc, selection }: EditorState): void {
  const { number, from } = doc.lineAt(selection.main.head);
  emit("at", number, selection.main.head - from + 1);
}

// goTo has the cursor at a line, and that in sight. The keyboard goes there too, for whoever has come by it.
const AROUND = 90; // how much there is to see above and below it
function goTo(line: number, keyboard = false): void {
  const at = startOf(line);
  change({ selection: { anchor: at }, effects: EditorView.scrollIntoView(at, { yMargin: AROUND }) });
  if (keyboard) view().focus();
}
defineExpose({ goTo });
</script>

<template>
  <div ref="host" class="nb-editor">
    <p :id="id" class="visually-hidden">
      {{ fixed ? "You can read it, and not change it." : "Tab indents a line. To get out, press Escape and then Tab." }}
    </p>
  </div>
</template>

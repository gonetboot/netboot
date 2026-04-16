<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { isolateHistory } from "@codemirror/commands";
import { Compartment, EditorState, type Extension, type TransactionSpec } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { onBeforeUnmount, onMounted, useId, useTemplateRef, watch } from "vue";

import type { SnippetFormat } from "@/content/formats";
import type { Edit } from "@/features/templates/api";
import { always, CHANGED, colours, difference, edited, WRONG } from "@/features/templates/editor";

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

const id = useId();
const host = useTemplateRef<HTMLElement>("host");
let view: EditorView;
const change = (to: TransactionSpec): void => view.dispatch(to);

// Each of these can become something else while somebody writes, and what they can undo stays.
const parts = { format: new Compartment(), fixed: new Compartment(), wraps: new Compartment() };
const asFormat = (): Extension => colours(props.format);
const asFixed = (): Extension => [
  EditorState.readOnly.of(props.fixed),
  EditorView.editable.of(!props.fixed),
  props.fixed ? EditorView.contentAttributes.of({ tabindex: "0" }) : [],
];
const asWraps = (): Extension => (props.wraps ? EditorView.lineWrapping : []);

let known = text.value; // to both the page and the editor

onMounted(() => {
  view = new EditorView({
    parent: host.value!,
    state: EditorState.create({
      doc: known,
      extensions: [
        always(props.label, id),
        parts.format.of(asFormat()),
        parts.fixed.of(asFixed()),
        parts.wraps.of(asWraps()),
        EditorView.updateListener.of(({ docChanged, selectionSet, state }) => {
          if (docChanged) text.value = known = state.doc.toString();
          if (docChanged || selectionSet) tellWhere(state);
        }),
      ],
    }),
  });
  change({ effects: [CHANGED.put.of(props.changed), WRONG.put.of(props.wrong)] });
  tellWhere(view.state);
});
onBeforeUnmount(() => view.destroy());

function tellWhere({ doc, selection }: EditorState): void {
  const { number, from } = doc.lineAt(selection.main.head);
  emit("at", number, selection.main.head - from + 1);
}

watch(text, (now) => {
  if (now !== known) change({ changes: difference(known, now), annotations: isolateHistory.of("full") });
});
watch(
  () => props.changed,
  (lines) => change({ effects: CHANGED.put.of(lines) }),
);
watch(
  () => props.wrong,
  (lines) => change({ effects: WRONG.put.of(lines) }),
);
watch(
  () => props.format,
  () => change({ effects: parts.format.reconfigure(asFormat()) }),
);
watch(
  () => props.fixed,
  () => change({ effects: parts.fixed.reconfigure(asFixed()) }),
);
watch(
  () => props.wraps,
  () => change({ effects: parts.wraps.reconfigure(asWraps()) }),
);

// ---- what the page can have it do

const AROUND = 90; // how much there is to see above and below a line that is gone to
const startOf = (line: number): number => view.state.doc.line(Math.min(line, view.state.doc.lines)).from;

// goTo has the cursor at a line, and that in sight. The keyboard goes there too, for whoever has come by it.
function goTo(line: number, keyboard = false): void {
  const at = startOf(line);
  change({ selection: { anchor: at }, effects: EditorView.scrollIntoView(at, { yMargin: AROUND }) });
  if (keyboard) view.focus();
}

// show has the cursor at a line too, but for somebody who is busy beside the file: the page stays where it is.
function show(line: number): void {
  const at = startOf(line);
  change({ selection: { anchor: at } });
  view.scrollDOM.scrollTop = view.lineBlockAt(at).top - view.scrollDOM.clientHeight / 2;
}

// put makes a change that the server has worked out, and shows it. It is one step to undo.
function put(edit: Edit): void {
  change({ changes: difference(known, edited(known, edit)), annotations: isolateHistory.of("full") });
  goTo(edit.found);
}

// insert has these words in a line of their own where the cursor is: in place of an empty line, or else after the one that
// it is in. What follows the last line end is an empty line too, which stays, because a file ends with that.
function insert(words: string): void {
  const { doc, selection } = view.state;
  const { number, text: there } = doc.lineAt(selection.main.head);
  const empty = !there.trim();
  const line = empty ? number : number + 1;
  put({ line, remove: empty && number < doc.lines ? 1 : 0, lines: [words], found: line });
}

defineExpose({ goTo, show, put, insert });
</script>

<template>
  <div ref="host" class="nb-editor">
    <p :id="id" class="visually-hidden">
      {{ fixed ? "You can read it, and not change it." : "Tab indents a line. To get out, press Escape and then Tab." }}
    </p>
  </div>
</template>

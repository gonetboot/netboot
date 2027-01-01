<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { Compartment, Prec, type TransactionSpec } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { computed, nextTick, onMounted, useTemplateRef, watch } from "vue";

import type { SnippetFormat } from "@/content/formats";
import type { Asked } from "@/features/templates/asked";
import { useEditor } from "@/features/templates/composables/useEditor";
import {
  asksFor,
  cutInto,
  cutting,
  fold,
  forms as asForms,
  pointAt,
  Slots,
  unfold,
  wrongAt,
  type Cut,
  type SlotKind,
} from "@/features/templates/cut";

defineOptions({ inheritAttrs: false });
// The text of a file, cut into its parts, each of which looks like a tile. It is still one text that somebody writes in.
// What stands between the lines and at their ends goes into the slots, each of which is told which part or note it is for.
export interface CutText extends Cut {
  body: string; // which it is of
}
const props = defineProps<{
  label: string;
  format: SnippetFormat;
  fixed: boolean;
  cut: CutText;
  problems: { body: string; at: { line: number; of: string }[] };
  changed: number[];
  wrong: number[];
  names: ReadonlySet<string>; // that something is known of, so it can be asked about
  forms: string[]; // the parts that are a form, which goes in the place of their lines
}>();
const text = defineModel<string>({ required: true });
const emit = defineEmits<{ ask: [about: Asked]; reveal: [part: string] }>();
defineSlots<{ [K in SlotKind]?: (props: { of: string }) => unknown }>();

const host = useTemplateRef<HTMLElement>("host");
const slots = new Slots();
const { extension, hides, goes } = cutting(slots);

let pointed = "";
function point(row = ""): void {
  if (row !== pointed) change({ effects: pointAt.of((pointed = row)) });
}
// What covers the head of the page covers the text as well.
const covered = (): number => Number.parseFloat(getComputedStyle(host.value!).scrollMarginTop) || 0;
const UNDER = 110; // the bar that saves

// Where all of it is forms there is no line to write in. Beside a form Tab goes on to the next field, and indents nothing.
const hasLines = computed(() => props.cut.parts.some(({ key }) => !props.forms.includes(key)));
const written = new Compartment();
const writable = () => (hasLines.value ? [] : Prec.high(EditorView.editable.of(false)));

const { id, view, change, startOf, insert } = useEditor(host, text, () => props, [
  extension,
  written.of(writable()),
  EditorView.lineWrapping,
  EditorView.scrollMargins.of(() => ({ top: covered(), bottom: UNDER })),
  EditorView.updateListener.of(({ selectionSet, state }) => {
    const part = selectionSet && hides(state, state.selection.main.head);
    if (part) emit("reveal", part);
  }),
  EditorView.domEventHandlers({
    click(event) {
      const on = (event.target as HTMLElement).closest<HTMLElement>("[data-name], [data-snippet]");
      if (!on) return;
      const { name = "", snippet = "" } = on.dataset;
      emit("ask", { name: snippet || name, snippet: !!snippet, with: [], at: on.getBoundingClientRect() });
    },
    mousemove: (event) => point((event.target as HTMLElement).closest<HTMLElement>("[data-row]")?.dataset.row),
    mouseleave: () => point(),
  }),
]);

// ---- what the page says of it

// Firefox has Tab go past all that can be pressed in a text, once somebody has pressed Escape to get out of that.
function toFirst(event: KeyboardEvent): void {
  const { contentDOM } = view();
  const first = contentDOM.querySelector<HTMLElement>("button");
  if (event.defaultPrevented || event.target !== contentDOM || !first) return;
  event.preventDefault();
  first.focus();
}

// What is said of another text than this is late, and something newer is under way.
const cutUp = (): TransactionSpec["effects"] => (props.cut.body === text.value ? [cutInto.of(props.cut)] : []);
const wrongs = (): TransactionSpec["effects"] =>
  props.problems.body === text.value ? [wrongAt.of(props.problems.at)] : [];
onMounted(() => {
  const says = [cutUp()!, wrongs()!, asForms.of(props.forms), asksFor.of(props.names)].flat();
  change({ effects: says });
  toLines([]);
});
watch(
  () => props.cut,
  () => change({ effects: cutUp() }),
);
watch(
  () => props.problems,
  () => change({ effects: wrongs() }),
);
watch(
  () => props.names,
  (names) => change({ effects: asksFor.of(names) }),
);
watch(
  () => props.forms,
  (now, before) => {
    change({ effects: asForms.of(now) });
    const gone = before.filter((part) => !now.includes(part));
    gone.forEach((part) => slots.close(part));
    toLines(gone);
  },
);
watch(hasLines, () => change({ effects: written.reconfigure(writable()) }));
// toLines has the cursor where somebody sees it, which is in the parts that are lines from now on (opened) if there are
// any. When they write a heading, the lines that they are in are another part, and stay lines.
function toLines(opened: string[]): void {
  const { state, hasFocus } = view();
  const part = hides(state, state.selection.main.head);
  const at = goes(state, opened);
  if (!hasFocus && at !== undefined) change({ selection: { anchor: at } });
  else if (hasFocus && part) emit("reveal", part);
  view().setTabFocusMode(props.forms.length > 0);
}

// ---- what the page can have it do

// goTo has a line in sight, below what covers the page.
function goTo(line: number, how: "start" | "center" = "center"): void {
  change({ effects: EditorView.scrollIntoView(startOf(line), { y: how, yMargin: how === "start" ? 0 : 5 }) });
}
// write has the cursor in a line, for whoever goes on there by the keyboard.
function write(line: number): void {
  change({ selection: { anchor: startOf(line) } });
  goTo(line);
  view().focus();
}
// topOf is how far down in the window a line is, also where that is not drawn.
const topOf = (line: number): number => view().documentTop + view().lineBlockAt(startOf(line)).top;
// drawn is what is in a slot, which there is only once it is in sight and the page has drawn into it.
async function drawn(kind: SlotKind, of: string): Promise<HTMLElement | undefined> {
  for (let tries = 0; tries < 40; tries++) {
    await nextTick();
    const element = slots.get(kind, of);
    if (element?.isConnected && element.childElementCount) return element;
    await new Promise((go) => requestAnimationFrame(go));
  }
  return undefined;
}
defineExpose({
  goTo,
  write,
  topOf,
  slot: (kind: SlotKind, of: string) => slots.get(kind, of),
  drawn,
  insert,
  unfold: (note: number) => change({ effects: unfold.of(note) }),
  fold: (note: number) => change({ effects: fold.of(note) }),
});
</script>

<template>
  <div ref="host" class="nb-editor nb-cut" v-bind="$attrs" @keydown.tab.exact="toFirst">
    <p :id="id" class="visually-hidden">
      <template v-if="fixed">You can read it, and not change it.</template>
      <template v-else-if="!forms.length">Tab indents a line. To get out, press Escape and then Tab.</template>
    </p>
  </div>
  <Teleport v-for="slot in slots.all.values()" :key="slot.key" :to="slot.element">
    <slot :name="slot.kind" :of="slot.of"></slot>
  </Teleport>
</template>

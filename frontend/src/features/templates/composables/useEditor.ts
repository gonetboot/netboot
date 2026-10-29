// SPDX-License-Identifier: Apache-2.0

import { isolateHistory } from "@codemirror/commands";
import { Compartment, EditorState, type Extension, type TransactionSpec } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { onBeforeUnmount, onMounted, useId, watch, type Ref } from "vue";

import type { SnippetFormat } from "@/content/formats";
import type { Edit, Lines } from "@/features/templates/api";
import { always, CHANGED, colours, differences, edited, WRONG } from "@/features/templates/editor";

export interface Told {
  label: string;
  format: SnippetFormat;
  fixed: boolean; // it is only to be read
  changed: number[]; // the lines that somebody has changed
  wrong: number[]; // and those that something is wrong with
}

export interface Editor {
  id: string; // of what the page says about it
  view: () => EditorView;
  change: (to: TransactionSpec) => void;
  startOf: (line: number) => number;
  insert: (words: string) => Lines["from"];
}

const SOON_MS = 500;

// useEditor has CodeMirror in an element (host), with the text of a file in it, to be written in or only to be read. What
// else it has are its extensions (more). A page changes the text too, and then the editor makes as little of it anew as it
// can, so that the cursor stays where it was.
export function useEditor(
  host: Readonly<Ref<HTMLElement | null>>,
  text: Ref<string>,
  told: () => Told,
  more: Extension,
): Editor {
  const id = useId();
  let view: EditorView;
  const change = (to: TransactionSpec): void => view.dispatch(to);

  // It can become a file of another format while somebody writes, and what they can undo stays.
  const format = new Compartment();

  let known = text.value; // to both the page and the editor
  onMounted(() => {
    const { fixed } = told(); // for good: a page begins anew for whoever may do more by now, or less
    view = new EditorView({
      parent: host.value!,
      state: EditorState.create({
        doc: known,
        extensions: [
          always(told().label, id),
          format.of(colours(told().format)),
          EditorState.readOnly.of(fixed),
          EditorView.editable.of(!fixed),
          fixed ? EditorView.contentAttributes.of({ tabindex: "0" }) : [],
          EditorView.updateListener.of(({ docChanged, state }) => {
            if (docChanged) text.value = known = state.doc.toString();
          }),
          more,
        ],
      }),
    });
    change({ effects: [CHANGED.put.of(told().changed), WRONG.put.of(told().wrong)] });
  });
  onBeforeUnmount(() => view.destroy());

  // What the page writes is a step to undo, or a part of the last one while somebody types in a field of it.
  let last = 0;
  watch(text, (now) => {
    if (now === known) return;
    const inField = document.activeElement?.matches("input, select, textarea");
    const goesOn = inField && performance.now() - last < SOON_MS;
    change({ changes: differences(known, now), annotations: goesOn ? [] : isolateHistory.of("before") });
    last = performance.now();
  });
  watch(
    () => told().changed,
    (lines) => change({ effects: CHANGED.put.of(lines) }),
  );
  watch(
    () => told().wrong,
    (lines) => change({ effects: WRONG.put.of(lines) }),
  );
  watch(
    () => told().format,
    (now) => change({ effects: format.reconfigure(colours(now)) }),
  );

  const startOf = (line: number): number => view.state.doc.line(Math.min(line, view.state.doc.lines)).from;
  function put(edit: Edit): void {
    change({ changes: differences(known, edited(known, edit)), annotations: isolateHistory.of("full") });
    change({ selection: { anchor: startOf(edit.found) } });
  }

  // insert has these words in a line of their own where the cursor is: in place of an empty line, or else after the one
  // that it is in. What follows the last line end is an empty line too, which stays, because a file ends with that.
  function insert(words: string): number {
    const { doc, selection } = view.state;
    const { number, text: there } = doc.lineAt(selection.main.head);
    const empty = !there.trim();
    const line = empty ? number : number + 1;
    put({ line, remove: empty && number < doc.lines ? 1 : 0, lines: [words], found: line });
    return line;
  }

  return { id, view: () => view, change, startOf, insert };
}

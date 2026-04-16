// SPDX-License-Identifier: Apache-2.0

import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { bracketMatching, HighlightStyle, indentUnit, StreamLanguage, syntaxHighlighting } from "@codemirror/language";
import { highlightSelectionMatches, search, searchKeymap } from "@codemirror/search";
import {
  EditorState,
  RangeSet,
  StateEffect,
  StateField,
  type Extension,
  type StateEffectType,
} from "@codemirror/state";
import {
  Decoration,
  EditorView,
  GutterMarker,
  gutterLineClass,
  highlightActiveLine,
  highlightActiveLineGutter,
  highlightSpecialChars,
  keymap,
  lineNumbers,
} from "@codemirror/view";
import { tags } from "@lezer/highlight";

import type { SnippetFormat } from "@/content/formats";
import type { Edit } from "@/features/templates/api";
import { nothingOpen, paintLine, type Kind, type Open, type Piece } from "@/utils/paint";

// What the editor is made of: CodeMirror, with our own colours, and with marks on some of the lines. How all of it looks
// is in styles/_workbench.scss.

// ---- the colours, which are those of every script and file on our pages

const TAGS: Record<Kind, string | null> = {
  plain: null,
  comment: "comment",
  command: "keyword",
  quoted: "string",
  filled: "meta",
};
const COLOURS = syntaxHighlighting(
  HighlightStyle.define([
    { tag: tags.comment, class: "nb-code-comment" },
    { tag: tags.keyword, class: "nb-code-command" },
    { tag: tags.string, class: "nb-code-quoted" },
    { tag: tags.meta, class: "nb-code-filled" },
  ]),
);

// What begins a comment, for the key that makes one of a line.
const COMMENTS: Partial<Record<SnippetFormat, object>> = {
  autoyast: { block: { open: "<!--", close: "-->" } },
  unattend: { block: { open: "<!--", close: "-->" } },
  ignition: {}, // JSON has none
};

export function colours(format: SnippetFormat): Extension {
  const language = StreamLanguage.define<{ open: Open; pieces: Piece[] }>({
    startState: () => ({ open: nothingOpen(), pieces: [] }),
    copyState: ({ open, pieces }) => ({ open: { ...open }, pieces: [...pieces] }),
    token(stream, state) {
      if (stream.sol()) state.pieces = paintLine(stream.string, format, state.open);
      const { kind, words } = state.pieces.shift()!; // together they are the whole line
      stream.pos += words.length;
      return TAGS[kind];
    },
    languageData: { commentTokens: COMMENTS[format] ?? { line: "#" } },
  });
  return [language, COLOURS];
}

// ---- lines that somebody has changed, and lines that something is wrong with

export interface Mark {
  put: StateEffectType<number[]>; // has it on these lines, and on no others
  extension: Extension;
}

// marks makes a mark for lines, which is a class on them and on their numbers. It stays with its line while somebody
// writes above that, until the page says anew which lines have it.
function marks(name: string): Mark {
  const put = StateEffect.define<number[]>();
  const onText = Decoration.line({ class: name });
  const onNumber = new (class extends GutterMarker {
    override elementClass = name;
  })();
  const extension = StateField.define({
    create: () => ({ text: Decoration.none, numbers: RangeSet.empty as RangeSet<GutterMarker> }),
    update({ text, numbers }, { changes, effects, newDoc }) {
      const lines = effects.findLast((effect) => effect.is(put))?.value as number[] | undefined;
      if (!lines) return { text: text.map(changes), numbers: numbers.map(changes) };
      const starts = lines.filter((n) => n <= newDoc.lines).map((n) => newDoc.line(n).from);
      return {
        text: Decoration.set(
          starts.map((at) => onText.range(at)),
          true,
        ),
        numbers: RangeSet.of(
          starts.map((at) => onNumber.range(at)),
          true,
        ),
      };
    },
    provide: (field) => [
      EditorView.decorations.from(field, ({ text }) => text),
      gutterLineClass.from(field, ({ numbers }) => numbers),
    ],
  });
  return { put, extension };
}
export const CHANGED = marks("nb-line-changed");
export const WRONG = marks("nb-line-wrong");

// ---- all of it

const WORDS = EditorState.phrases.of({
  next: "Next",
  previous: "Previous",
  "match case": "Match case",
  regexp: "Regular expression",
  "by word": "Whole words",
  replace: "Replace",
  "replace all": "Replace all",
  close: "Close",
  go: "Go",
});

// always is what the editor has whatever is in it. The page lets nobody write styles into it but who has its pass, which
// it was sent with.
export const always = (label: string, description: string): Extension => [
  EditorView.cspNonce.of(document.querySelector<HTMLElement>('meta[property="csp-nonce"]')?.nonce ?? ""),
  EditorView.contentAttributes.of({ "aria-label": label, "aria-describedby": description }),
  lineNumbers(),
  highlightActiveLine(),
  highlightActiveLineGutter(),
  highlightSpecialChars(),
  highlightSelectionMatches(),
  bracketMatching(),
  history(),
  search({ top: true }),
  indentUnit.of("  "),
  EditorState.tabSize.of(2),
  keymap.of([...searchKeymap, ...historyKeymap, ...defaultKeymap, indentWithTab]),
  CHANGED.extension,
  WRONG.extension,
  WORDS,
];

// ---- what changes from outside

interface Replaced {
  from: number;
  to: number;
  insert: string;
}

// difference is the smallest change that makes one text of another, so that the cursor stays where it was, and an undo
// shows what it was that changed.
export function difference(before: string, after: string): Replaced {
  const least = Math.min(before.length, after.length);
  let from = 0;
  while (from < least && before[from] === after[from]) from++;
  let same = 0;
  while (same < least - from && before.at(-1 - same) === after.at(-1 - same)) same++;
  return { from, to: before.length - same, insert: after.slice(from, after.length - same) };
}

// edited is a text with a change in it.
export function edited(text: string, { line, remove, lines }: Edit): string {
  const all = text.split("\n");
  all.splice(line - 1, remove, ...lines);
  return all.join("\n");
}

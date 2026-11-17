// SPDX-License-Identifier: Apache-2.0

import {
  EditorState,
  StateEffect,
  StateField,
  type ChangeDesc,
  type Extension,
  type Range,
  type Text,
} from "@codemirror/state";
import { Decoration, EditorView, ViewPlugin, WidgetType, type DecorationSet, type ViewUpdate } from "@codemirror/view";
import { shallowReactive } from "vue";

import type { Lines } from "@/features/templates/api";

// A file in one editor that is cut into its parts, each of which looks like a tile. CodeMirror draws the lines. What stands
// between them and at their ends are empty elements (slots), in which the page has its components draw.
//
// Where everything is, the server says a moment after somebody has stopped writing. Until then it goes along with the lines.

// ---- the slots

export type SlotKind =
  | "head" // of a part, in the place of its heading
  | "foot" // under its last line
  | "form" // in the place of all of it
  | "note" // in the place of what is folded away
  | "fold" // at the end of the first line of a note that is not
  | "label" // at the end of the first line of some rows
  | "problem"; // under the line that it is on
export interface Slot {
  key: string;
  kind: SlotKind;
  of: string; // which part, note or problem, and for a label the rows, one to a line
  element: HTMLElement;
}

export class Slots {
  readonly all = shallowReactive(new Map<string, Slot>());

  // A form stays as it is while somebody scrolls to where it is out of sight, and CodeMirror takes it off the page.
  take(kind: SlotKind, of: string, nth: number): HTMLElement {
    const key = keyOf(kind, of, nth);
    const had = this.all.get(key);
    if (had && kind === "form") return had.element;
    const element = document.createElement(kind === "label" || kind === "fold" ? "span" : "div");
    element.className = `nb-cut-slot nb-cut-slot-${kind}`;
    this.all.set(key, { key, kind, of, element });
    return element;
  }
  drop(kind: SlotKind, of: string, nth: number, element: HTMLElement): void {
    const key = keyOf(kind, of, nth);
    if (kind !== "form" && this.all.get(key)?.element === element) this.all.delete(key);
  }
  get(kind: SlotKind, of: string): HTMLElement | undefined {
    return this.all.get(keyOf(kind, of, 0))?.element;
  }
  close(part: string): void {
    this.all.delete(keyOf("form", part, 0));
  }
}
const keyOf = (kind: SlotKind, of: string, nth: number): string => `${kind} ${nth} ${of}`;

// About how high they are, until one is drawn.
const HIGH: Partial<Record<SlotKind, number>> = { head: 62, foot: 30, note: 32, form: 420, problem: 60 };

class InSlot extends WidgetType {
  constructor(
    readonly slots: Slots,
    readonly kind: SlotKind,
    readonly of: string,
    readonly nth = 0, // some rows are in two places
  ) {
    super();
  }
  override eq({ kind, of, nth }: InSlot): boolean {
    return kind === this.kind && of === this.of && nth === this.nth;
  }
  override toDOM(): HTMLElement {
    return this.slots.take(this.kind, this.of, this.nth);
  }
  override destroy(element: HTMLElement): void {
    this.slots.drop(this.kind, this.of, this.nth, element);
  }
  override ignoreEvent(): boolean {
    return true; // it is for whoever draws there
  }
  override get estimatedHeight(): number {
    return HIGH[this.kind] ?? -1;
  }
}

// ---- what the page says

export interface Cut {
  parts: (Lines & { key: string; heading: number })[];
  notes: Lines[];
  rows: { key: string; lines: Lines[] }[];
}
export const cutInto = StateEffect.define<Cut>();
export const wrongAt = StateEffect.define<{ line: number; of: string }[]>(); // the problems that are on a line
export const forms = StateEffect.define<string[]>(); // the parts that are a form
export const unfold = StateEffect.define<number>(); // a note, by its number
export const fold = StateEffect.define<number>();

// ---- where everything is

interface Span {
  from: number;
  to: number;
}
interface Laid {
  parts: (Span & { key: string; heading: number })[]; // where its heading ends, or -1 when it has none
  notes: (Span & { open: boolean })[];
  runs: (Span & { row: string })[];
  problems: { at: number; of: string }[];
  forms: string[];
}

const spanOf = (doc: Text, { from, to }: Lines): Span => ({
  from: doc.line(Math.min(from, doc.lines)).from,
  to: doc.line(Math.min(to, doc.lines)).to,
});

// What is written at either end of some lines is a part of them. Lines that are gone are nowhere.
function along<S extends Span>(some: S[], changes: ChangeDesc, doc: Text): S[] {
  return some.flatMap((span) => {
    if (changes.touchesRange(span.from, span.to) === "cover") return [];
    const from = doc.lineAt(changes.mapPos(span.from, -1)).from;
    const to = doc.lineAt(changes.mapPos(span.to, 1)).to;
    return [{ ...span, from, to }];
  });
}
// The first begins where the text does, and the last goes to its end, also where that is an empty line.
function filled(parts: Laid["parts"], doc: Text): Laid["parts"] {
  if (parts.length) [parts[0]!.from, parts.at(-1)!.to] = [0, doc.length];
  return parts;
}
function follow(laid: Laid, changes: ChangeDesc, doc: Text): Laid {
  const parts: Laid["parts"] = [];
  for (const part of along(laid.parts, changes, doc)) {
    const last = parts.at(-1);
    if (last && part.from <= last.to) {
      last.to = Math.max(last.to, part.to); // somebody has made one line of the end of the one and this one
      continue;
    }
    if (last) last.to = part.from - 1;
    parts.push({ ...part, heading: part.heading < 0 ? -1 : doc.lineAt(changes.mapPos(part.heading, -1)).to });
  }
  return {
    ...laid,
    parts: filled(parts, doc),
    notes: along(laid.notes, changes, doc),
    runs: along(laid.runs, changes, doc),
    problems: laid.problems.map(({ at, of }) => ({ at: changes.mapPos(at), of })),
  };
}

function lay(laid: Laid, { parts, notes, rows }: Cut, doc: Text): Laid {
  const open = laid.notes.filter((note) => note.open);
  const heading = (part: Cut["parts"][number]): number =>
    part.heading ? doc.line(Math.min(part.from + part.heading - 1, doc.lines)).to : -1;
  return {
    ...laid,
    parts: filled(
      parts.map((part) => ({ ...spanOf(doc, part), key: part.key, heading: heading(part) })),
      doc,
    ),
    notes: notes
      .map((note) => spanOf(doc, note))
      .map((note) => ({ ...note, open: open.some(({ from, to }) => from <= note.to && to >= note.from) })),
    runs: rows
      .flatMap(({ key, lines }) => lines.map((some) => ({ ...spanOf(doc, some), row: key })))
      .sort((a, b) => a.from - b.from || a.to - b.to),
  };
}

// ---- drawn

interface Drawn {
  laid: Laid;
  all: DecorationSet;
  hidden: DecorationSet; // which the cursor goes past
  labelled: ReadonlySet<number>; // lines that have something at their end, by where they begin
}

const isBlank = (text: string): boolean => !text.trim();
const isFolded = ({ from, to, open }: Laid["notes"][number], doc: Text): boolean =>
  !open && doc.lineAt(from).number < doc.lineAt(to).number;

function draw(slots: Slots, laid: Laid, doc: Text): Drawn {
  const all: Range<Decoration>[] = [];
  const hidden: Range<Decoration>[] = [];
  const labelled = new Set<number>();

  const before = (kind: SlotKind, of: string, at: number): void =>
    void all.push(Decoration.widget({ widget: new InSlot(slots, kind, of), block: true, side: -1 }).range(at));
  const instead = (kind: SlotKind, of: string, from: number, to: number): void => {
    const range = Decoration.replace({ widget: new InSlot(slots, kind, of), block: true }).range(from, to);
    all.push(range);
    hidden.push(range);
  };
  // What stands under a line hangs on the start of the next one. At the end of its own, the first letter that is typed
  // there would take the line end with it.
  const under = (kind: SlotKind, of: string, at: number, side: number): void => {
    const { to } = doc.lineAt(at);
    const last = to === doc.length;
    const widget = new InSlot(slots, kind, of);
    all.push(Decoration.widget({ widget, block: true, side: last ? side : side - 20 }).range(last ? to : to + 1));
  };
  const atEnd = (kind: SlotKind, of: string, from: number, nth?: number): void => {
    labelled.add(from);
    all.push(Decoration.widget({ widget: new InSlot(slots, kind, of, nth), side: 1 }).range(doc.lineAt(from).to));
  };

  const shown = laid.parts.filter(({ key }) => !laid.forms.includes(key));
  const isShown = (at: number): boolean =>
    shown.some(({ from, to, heading }) => at >= from && at <= to && at > heading);

  for (const { key, from, to } of laid.parts) if (laid.forms.includes(key)) instead("form", key, from, to);
  for (const { key, from, to, heading } of shown) {
    if (heading < 0) before("head", key, from);
    else instead("head", key, from, heading);
    under("foot", key, to, 5);
  }
  laid.notes.forEach((note, i) => {
    if (!isShown(note.from)) return;
    if (isFolded(note, doc)) instead("note", String(i), note.from, note.to);
    else if (note.open) atEnd("fold", String(i), note.from);
  });

  const labels = new Map<number, string[]>();
  for (const { from, row } of laid.runs) if (isShown(from)) labels.set(from, [...(labels.get(from) ?? []), row]);
  const times = new Map<string, number>();
  for (const [from, its] of labels) {
    const rows = its.join("\n");
    const nth = times.get(rows) ?? 0;
    times.set(rows, nth + 1);
    atEnd("label", rows, from, nth);
  }
  for (const { at, of } of laid.problems) if (isShown(at)) under("problem", of, at, 1);

  return { laid, all: Decoration.set(all, true), hidden: Decoration.set(hidden, true), labelled };
}

const EMPTY: Laid = { parts: [], notes: [], runs: [], problems: [], forms: [] };

function drawing(slots: Slots): StateField<Drawn> {
  return StateField.define<Drawn>({
    create: ({ doc }) => draw(slots, EMPTY, doc),
    update(drawn, { changes, docChanged, effects, newDoc }) {
      let laid = docChanged ? follow(drawn.laid, changes, newDoc) : drawn.laid;
      const at = (n: number): number => newDoc.line(Math.min(n, newDoc.lines)).from;
      const turned = (n: number, open: boolean): Laid["notes"] =>
        laid.notes.map((note, i) => (i === n ? { ...note, open } : note));
      for (const effect of effects) {
        if (effect.is(cutInto)) laid = lay(laid, effect.value, newDoc);
        else if (effect.is(wrongAt)) {
          laid = { ...laid, problems: effect.value.map(({ line, of }) => ({ at: at(line), of })) };
        } else if (effect.is(forms)) laid = { ...laid, forms: effect.value };
        else if (effect.is(unfold)) laid = { ...laid, notes: turned(effect.value, true) };
        else if (effect.is(fold)) laid = { ...laid, notes: turned(effect.value, false) };
      }
      return laid === drawn.laid ? drawn : draw(slots, laid, newDoc);
    },
    provide: (field) => [
      EditorView.decorations.from(field, ({ all }) => all),
      EditorView.atomicRanges.of((view) => view.state.field(field).hidden),
    ],
  });
}

// ---- the lines that are in sight: their numbers, whose they are, and what in them can be asked about

export const pointAt = StateEffect.define<string>(); // the row that the mouse is on, and "" for none
export const asksFor = StateEffect.define<ReadonlySet<string>>(); // the names that something is known of
const looking = StateField.define<{ pointed: string; names: ReadonlySet<string> }>({
  create: () => ({ pointed: "", names: new Set() }),
  update(look, { effects }) {
    for (const effect of effects) {
      if (effect.is(pointAt)) look = { ...look, pointed: effect.value };
      else if (effect.is(asksFor)) look = { ...look, names: effect.value };
    }
    return look;
  },
});

const ASKS =
  /\{\{[-+]?[\s(]*([a-z][\w.]*)[^}]*\}\}|\{%[-+]?\s*include\s+["']([^"']+)["']\s*[-+]?%\}|\{%[-+]?\s*(?:el)?if\s+(?:not\s+)?([a-z][\w.]*)[^%]*%\}/g;

function lined(field: StateField<Drawn>, { state, visibleRanges }: EditorView): DecorationSet {
  const { laid, labelled } = state.field(field);
  const { pointed, names } = state.field(looking);
  const { doc } = state;
  // An empty line at either end of a part is no more than some room, but where there is nothing else to write in.
  const edges = new Set(
    laid.parts.flatMap(({ from, to, heading }) => {
      const [first, last] = [heading < 0 ? from : heading + 1, doc.lineAt(to).from];
      return last - first > 1 ? [first, last] : [];
    }),
  );
  const all: Range<Decoration>[] = [];
  let seen = -1; // the last line, because two ranges can be on one
  for (const { from, to } of visibleRanges) {
    for (let at = from; at <= to;) {
      const line = doc.lineAt(at);
      at = line.to + 1;
      if (line.number <= seen) continue;
      seen = line.number;
      const row = laid.runs.find((run) => run.from <= line.from && run.to >= line.to)?.row;
      const classes = ["nb-cut-line"];
      if (edges.has(line.from) && isBlank(line.text)) classes.push("nb-cut-edge");
      if (labelled.has(line.from)) classes.push("nb-cut-labelled");
      if (row && row === pointed) classes.push("nb-cut-pointed");
      const attributes = { "data-n": String(line.number), ...(row && { "data-row": row }) };
      all.push(Decoration.line({ class: classes.join(" "), attributes }).range(line.from));
      if (laid.notes.some((note) => note.from <= line.from && note.to >= line.to)) continue;
      for (const { 0: words, 1: value, 2: snippet, 3: condition, index } of line.text.matchAll(ASKS)) {
        const name = value ?? condition;
        if (!snippet && !(name && names.has(name))) continue;
        const asks: Record<string, string> = snippet ? { "data-snippet": snippet } : { "data-name": name! };
        const mark = Decoration.mark({ class: "nb-cut-asks", attributes: asks });
        all.push(mark.range(line.from + index, line.from + index + words.length));
      }
    }
  }
  return Decoration.set(all, true);
}

const lines = (field: StateField<Drawn>): Extension =>
  ViewPlugin.fromClass(
    class {
      decorations: DecorationSet;
      constructor(view: EditorView) {
        this.decorations = lined(field, view);
      }
      update({ view, docChanged, viewportChanged, startState, state }: ViewUpdate): void {
        const same =
          startState.field(field) === state.field(field) && startState.field(looking) === state.field(looking);
        if (docChanged || viewportChanged || !same) this.decorations = lined(field, view);
      }
    },
    { decorations: ({ decorations }) => decorations },
  );

// ---- all of it

export interface Cutting {
  extension: Extension;
  hides: (state: EditorState, at: number) => string | undefined; // the part whose form is where a line would be
  goes: (state: EditorState, opened: string[]) => number | undefined; // the cursor, once these are their lines
}

const holds = ({ from, to }: Span, at: number): boolean => at >= from && at <= to;
const beginning = ({ from, to, heading }: Laid["parts"][number]): number =>
  heading < 0 ? from : Math.min(heading + 1, to);

// around is all the lines about a place that no form is between.
function around({ parts, forms: not }: Laid, at: number): Span | undefined {
  const isShown = (n: number): boolean => !!parts[n] && !not.includes(parts[n].key);
  let first = parts.findIndex((part) => holds(part, at));
  let last = first;
  if (!isShown(first)) return undefined;
  while (isShown(first - 1)) first--;
  while (isShown(last + 1)) last++;
  return { from: beginning(parts[first]!), to: parts[last]!.to };
}

export function cutting(slots: Slots): Cutting {
  const field = drawing(slots);

  // One press of a key beside something folded would take away what nobody sees.
  const guard = EditorState.changeFilter.of((change) => {
    if (!change.isUserEvent("delete.backward") && !change.isUserEvent("delete.forward")) return true;
    if (!change.startState.selection.main.empty) return true;
    const kept: number[] = [];
    const { length } = change.startState.doc;
    change.startState.field(field).hidden.between(0, length, (from, to) => {
      const [start, end] = [Math.max(0, from - 1), Math.min(length, to + 1)];
      if (kept.length && kept.at(-1)! >= start) kept[kept.length - 1] = end;
      else kept.push(start, end);
    });
    return kept;
  });

  // Whoever finds a word in a note, or goes to a line of it, wants to see it.
  const reveal = EditorState.transactionExtender.of(({ selection, docChanged, startState }) => {
    if (!selection || docChanged) return null;
    const { head } = selection.main;
    const { laid } = startState.field(field);
    const at = laid.notes.findIndex((note) => isFolded(note, startState.doc) && head > note.from && head < note.to);
    return at < 0 ? null : { effects: unfold.of(at) };
  });

  const hides = (state: EditorState, at: number): string | undefined => {
    const { laid } = state.field(field);
    return laid.parts.find((part) => laid.forms.includes(part.key) && holds(part, at))?.key;
  };
  const goes = (state: EditorState, opened: string[]): number | undefined => {
    const { laid } = state.field(field);
    const { head } = state.selection.main;
    const shown = laid.parts.filter(({ key }) => !laid.forms.includes(key));
    const its = shown.filter(({ key }) => opened.includes(key));
    const all = its.length ? its : shown;
    const isThere = all.some((part) => head >= beginning(part) && head <= part.to);
    return all[0] && !isThere ? beginning(all[0]) : undefined;
  };

  // Nobody sees a cursor in a form. Whoever goes on by the keyboard, or takes hold of everything, stays in the lines that
  // they are in. Only a word that somebody looks for is found in a form too, which turns into its lines then.
  const stay = EditorState.transactionFilter.of((change) => {
    const { selection, startState } = change;
    if (!selection || !change.isUserEvent("select") || change.isUserEvent("select.search")) return change;
    const { laid } = startState.field(field);
    const { anchor, head, empty } = selection.main;
    if (!laid.forms.length || (empty && !hides(startState, head))) return change;
    const near = around(laid, startState.selection.main.head);
    if (!near) return [];
    const into = (at: number): number => Math.max(near.from, Math.min(near.to, at));
    return [change, { selection: { anchor: into(anchor), head: into(head) }, sequential: true }];
  });
  return { extension: [field, looking, lines(field), guard, reveal, stay], hides, goes };
}

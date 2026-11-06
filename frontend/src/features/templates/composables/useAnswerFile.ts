// SPDX-License-Identifier: Apache-2.0

import { computed, ref, shallowRef, watch, type ComputedRef, type Ref } from "vue";

import { ApiError } from "@/api/http";
import { useLoad, type Load } from "@/composables/useLoad";
import type { SnippetFormat } from "@/content/formats";
import {
  getFormat,
  placeDirective,
  readText,
  takeOutDirective,
  type Edited,
  type FormatInFull,
  type Lines,
  type Problem,
  type Reading,
  type Values,
} from "@/features/templates/api";
import { useWhileWriting } from "@/features/templates/composables/useWhileWriting";
import type { Written } from "@/features/templates/composables/useWriting";
import { edited } from "@/features/templates/editor";
import { isAbout, isIn, isOf, viewOf, type Part, type Row, type View } from "@/features/templates/settings";
import { hunks, moved, type Hunk } from "@/utils/lines";

// Known is what the server says of a text.
export interface Known {
  body: string;
  format: SnippetFormat;
  reading: Reading;
}
export interface KnownView extends View {
  body: string; // which it is of
}

export interface AnswerFile {
  format: Load<FormatInFull>;
  known: Readonly<Ref<Known | undefined>>; // which can be of the text as it was half a second ago
  error: Ref<string>; // why there is nothing newer
  view: ComputedRef<KnownView | undefined>; // of the last text that could be read

  // What somebody does by the settings. The server knows how each is written. All of it is done one after the other, and
  // is over once it is in the text, or cannot be.
  add: (directive: string, values?: Values) => Promise<string>; // which row it is then
  change: (row: string, directive: string, values: Values) => Promise<void>;
  takeOut: (row: string) => Promise<void>;
  mend: (problem: Problem) => Promise<void>;
  ready: () => Promise<unknown>; // what is known is of the text as it is, with what somebody wrote in it a moment ago
  settled: () => Promise<void>; // nothing is on its way any more
  replaced: () => void; // the text is another one now, for which nothing that is on its way is wanted any more
  times: Readonly<Ref<number>>; // that it was. What somebody has half written in a field is not wanted any more either

  now: (lines: Lines) => Lines; // where some of the lines of the view are in the text as it is
  write: (lines: Lines, words: string) => void; // in place of some lines of that
  isChanged: (part: Part) => boolean;
  putBack: (part: Part) => void; // as it was saved
}

interface Job {
  row: string;
  directive: string;
  values: Values;
  ask: (on: Known) => Promise<Edited>;
  then?: (before: Known) => void; // it is in the text
  over: PromiseWithResolvers<string>;
}

// useAnswerFile is an answer file as its settings, whatever it is written in: what it says, what else it could, what is
// wrong with it, and each of that to be changed. The text is still what counts, and somebody can write in that meanwhile.
export function useAnswerFile(draft: Ref<Written>, saved: () => string): AnswerFile {
  const format = useLoad(() => getFormat(draft.value.format));
  watch(() => draft.value.format, format.load, { immediate: true });

  const reading = useWhileWriting([() => draft.value.body, () => draft.value.format], async (signal) => {
    const { body, format: which } = draft.value;
    return { body, format: which, reading: await readText(which, body, signal) };
  });
  const known = reading.answer;

  // While it cannot be read, because somebody is in the middle of a line of XML say, it has the parts that it had, and what
  // is wrong with it is where that would be there.
  const readable = computed<Known | undefined>((before) => {
    const now = known.value;
    if (!now?.reading.unreadable || before?.format !== now.format) return now;
    const since = hunks(now.body, before.body);
    const there = (line: number): number => (line ? moved({ from: line, to: line }, since).to : 0);
    const problems = now.reading.problems.map((one) => ({ ...one, line: there(one.line), also: there(one.also) }));
    return { ...before, reading: { ...before.reading, problems } };
  });
  const viewed = (of: Known | undefined): KnownView | undefined => {
    const it = format.data.value;
    return of && it?.id === of.format ? { ...viewOf(it, of.body, of.reading), body: of.body } : undefined;
  };
  const view = computed(() => viewed(readable.value));

  // ---- what changes it

  const jobs: Job[] = [];
  let working: Promise<void> | undefined;
  let doing: Job | undefined;

  // Some of it begins with a look at the text as it is, and is no job before that.
  const beginning = new Set<Promise<unknown>>();
  function begun<T>(it: Promise<T>): Promise<T> {
    const over = (): void => void beginning.delete(it);
    beginning.add(it);
    it.then(over, over);
    return it;
  }
  async function settled(): Promise<void> {
    while (beginning.size || working) await Promise.allSettled([...beginning, working]);
  }

  const isNow = (on: Known | undefined): on is Known =>
    on?.body === draft.value.body && on.format === draft.value.format;
  async function readNow(): Promise<Known> {
    for (;;) {
      if (isNow(known.value)) return known.value;
      const { body, format: which } = draft.value;
      const got = { body, format: which, reading: await readText(which, body) };
      if (isNow(got)) reading.know(got);
    }
  }
  function put(edit: Edited): void {
    const { body, format: which } = draft.value;
    draft.value.body = edited(body, edit);
    reading.know({ body: draft.value.body, format: which, reading: edit.reading });
  }
  function rowOn(line: number, directive: string): string {
    const all = view.value?.rows.filter((row) => isOf(row, line)) ?? [];
    return (all.find(({ way }) => way.id === directive) ?? all[0])?.key ?? "";
  }

  // Somebody may write on in the text while the server thinks about it. Then it can belong elsewhere, and is asked again.
  async function once(job: Job): Promise<void> {
    const { directive, ask, over } = job;
    try {
      while (doing === job) {
        const on = await readNow();
        const edit = await ask(on);
        if (doing !== job || !isNow(on)) continue;
        put(edit);
        job.then?.(on);
        return over.resolve(rowOn(edit.found, directive));
      }
      over.resolve("");
    } catch (e) {
      over.reject(e);
    }
  }
  async function work(): Promise<void> {
    while ((doing = jobs.shift())) await once(doing);
    working = undefined;
  }
  // Whoever types in a field is quicker than the server. Of what still waits for the same row only the last counts.
  function begin(job: Omit<Job, "over">): Promise<string> {
    const waits = jobs.find(({ row, directive }) => row && row === job.row && directive === job.directive);
    if (waits) {
      Object.assign(waits.values, job.values);
      return waits.over.promise;
    }
    const over = Promise.withResolvers<string>();
    jobs.push({ ...job, over });
    working ??= work();
    return over.promise;
  }
  const times = ref(0);
  function replaced(): void {
    jobs.splice(0).forEach(({ over }) => over.resolve(""));
    doing = undefined;
    times.value++;
    void reading.ask();
  }

  // rowNow is a row as it is by then.
  function rowNow(key: string): Row {
    const row = view.value?.rows.find((one) => one.key === key);
    if (!row) throw new ApiError(404, "It is not in the file any more.");
    return row;
  }
  const change = async (key: string, directive: string, values: Values): Promise<void> => {
    const all = { ...values };
    const ask = async ({ body, format: which }: Known): Promise<Edited> =>
      placeDirective(which, body, directive, all, rowNow(key).said.lines[0]!.from);
    await begin({ row: key, directive, values: all, ask });
  };

  // What was taken out comes back as it was, for as long as nothing else has changed. What is there already stays as it is,
  // but where it only is in the wrong place.
  const out = new Map<string, { row: string; before: Known; after: string }>();
  const takeOut = async (key: string): Promise<void> => {
    let which = "";
    const ask = async ({ body, format: its }: Known): Promise<Edited> => {
      const { setting, way, said } = rowNow(key);
      which = setting.id;
      return takeOutDirective(its, body, way.id, said.lines[0]!.from);
    };
    const then = (before: Known): void => void out.set(which, { row: key, before, after: draft.value.body });
    await begin({ row: key, directive: "", values: {}, ask, then });
  };
  async function add(directive: string, values?: Values): Promise<string> {
    const { problems } = (await readNow()).reading;
    const setting = view.value?.settings.find((one) => isAbout(one, directive));
    const there = view.value?.rows.find((row) => row.setting === setting);
    if (there && !setting!.ways[0]!.repeatable && !problems.some(({ mend }) => mend === directive)) return there.key;
    const was = out.get(setting?.id ?? "");
    if (was && !values && !working && was.after === draft.value.body && was.before.format === draft.value.format) {
      draft.value.body = was.before.body;
      reading.know(was.before);
      return was.row;
    }
    const ask = ({ body, format: which }: Known): Promise<Edited> => placeDirective(which, body, directive, values);
    return begin({ row: "", directive, values: {}, ask });
  }

  function write({ from, to }: Lines, words: string): void {
    const change = { line: from, remove: to - from + 1, lines: words.split("\n"), found: from };
    draft.value.body = edited(draft.value.body, change);
  }
  async function mend({ title, more }: Problem): Promise<void> {
    const { problems } = (await readNow()).reading;
    const fix = problems.find((one) => one.fix && one.title === title && one.more === more)?.fix;
    if (fix) draft.value.body = edited(draft.value.body, fix);
    await reading.ask();
  }

  // ---- what was saved, which is read when somebody opens it, and again once something else is

  const before = shallowRef<View>();
  watch(
    [view, saved],
    ([now, body]) => {
      if (now?.body === body) before.value = now;
    },
    { immediate: true, flush: "sync" },
  );
  const changes = computed(() => hunks(saved(), draft.value.body));
  const since = computed(() => hunks(view.value?.body ?? "", view.value ? draft.value.body : ""));
  const now = (lines: Lines): Lines => moved(lines, since.value);

  // A setting can have lines in other parts too. These go with the part that it is changed in.
  const linesOf = (key: string, of: View | undefined): Lines[] => {
    const part = of?.parts.find((one) => one.key === key);
    return part ? [part, ...part.rows.flatMap(({ said }) => said.lines)] : [];
  };
  function changesOf({ key }: Part): Hunk[] {
    const [was, is] = [linesOf(key, before.value), linesOf(key, view.value).map(now)];
    const touches = (some: Lines[], first: number, { length }: string[]): boolean =>
      some.some(({ from, to }) => from < first + length && to >= first);
    return changes.value.filter(
      ({ before: first, after, gone, come }) => touches(was, first, gone) || touches(is, after, come),
    );
  }
  function putBack(part: Part): void {
    const lines = draft.value.body.split("\n");
    for (const { after, gone, come } of changesOf(part).reverse()) lines.splice(after - 1, come.length, ...gone);
    draft.value.body = lines.join("\n");
    replaced();
  }

  return {
    format,
    known,
    error: reading.error,
    view,
    add: (directive, values) => begun(add(directive, values)),
    change,
    takeOut,
    mend: (problem) => begun(mend(problem)),
    ready: readNow,
    settled,
    replaced,
    times,
    now,
    write,
    isChanged: (part) => changesOf(part).length > 0,
    putBack,
  };
}

// partOf is the part that a row is in.
export const partOf = (view: View | undefined, row: string): Part | undefined => {
  const line = view?.rows.find(({ key }) => key === row)?.said.lines[0]?.from;
  return line === undefined ? undefined : view!.parts.find((part) => isIn(part, line));
};

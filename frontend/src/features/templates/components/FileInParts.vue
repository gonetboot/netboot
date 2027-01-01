<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef, watch } from "vue";

import { errorMessage } from "@/api/http";
import BaseNote from "@/components/BaseNote.vue";
import BaseSegments from "@/components/BaseSegments.vue";
import BaseSquare from "@/components/BaseSquare.vue";
import CopyButton from "@/components/CopyButton.vue";
import { useLoad } from "@/composables/useLoad";
import { FORMATS } from "@/content/formats";
import { lookOfSection, type Look } from "@/content/sections";
import { VARIABLES } from "@/content/variables";
import { getSnippets, getVariables, type Problem, type TemplateInFull } from "@/features/templates/api";
import type { Asked } from "@/features/templates/asked";
import AskedCard from "@/features/templates/components/AskedCard.vue";
import CutEditor, { type CutText } from "@/features/templates/components/CutEditor.vue";
import PartForm from "@/features/templates/components/PartForm.vue";
import ProblemNote from "@/features/templates/components/ProblemNote.vue";
import SentFile from "@/features/templates/components/SentFile.vue";
import SettingFinder from "@/features/templates/components/SettingFinder.vue";
import { partOf, type AnswerFile } from "@/features/templates/composables/useAnswerFile";
import { useAsCode } from "@/features/templates/composables/useAsCode";
import type { Writing } from "@/features/templates/composables/useWriting";
import { hitsFor, hitsIn, type Hit } from "@/features/templates/find";
import { isIn, isOf, type Part } from "@/features/templates/settings";
import { includesIn, lineOf } from "@/features/templates/words";
import { useToastsStore } from "@/stores/toasts";
import { slug } from "@/utils/slug";
import { some } from "@/utils/words";

// An answer file over the whole width of the page, cut into its parts, each of which looks like a tile and is its fields.
// One of them can be its lines instead, where a setting has its plain name at the end of its own, and so it is for whoever
// may only read and for what has no fields. The file can be shown as code too, which is all of its lines and nothing
// between them, and in its place there can be what a machine gets.
const props = defineProps<{
  template: TemplateInFull;
  writing: Writing;
  file: AnswerFile;
  may: boolean;
}>();
const { draft, news } = props.writing;
const toasts = useToastsStore();

const editor = useTemplateRef("editor");
const sent = useTemplateRef("sent");

type Way = "file" | "code" | "machine";
const asCode = useAsCode(props.template.id);
const way = ref<Way>(asCode.value ? "code" : "file");
const machine = ref(props.template.written_for[0]?.id ?? 0);

// ---- what is known of it

const view = props.file.view;
const known = props.file.known;
const isNow = computed(() => known.value?.body === draft.value.body);

const inOne = (): CutText => ({
  body: draft.value.body,
  parts: [{ key: ALL, from: 1, to: draft.value.body.split("\n").length, heading: 0 }],
  notes: [],
  rows: [],
});
const cut = computed<CutText | undefined>((before) => {
  if (way.value === "code") return inOne();
  const now = view.value;
  if (now)
    return {
      body: now.body,
      parts: now.parts,
      notes: now.notes,
      rows: now.rows.map(({ key, said }) => ({ key, lines: said.lines })),
    };
  // Nobody can say anything about it, and it is still a file to be written.
  const why = props.file.error.value || props.file.format.error.value;
  // Another format is read anew. Until that is done it stays as it was, and so does what somebody can undo.
  return why ? inOne() : before;
});
const byKey = computed(() => new Map(view.value?.parts.map((part) => [part.key, part])));
const partsRows = computed(() => new Map(view.value?.rows.map((row) => [row.key, row])));

const problems = computed(() => known.value?.reading.problems ?? []);
const atLines = computed(() => ({
  body: known.value?.body ?? "",
  at: problems.value.flatMap(({ line }, i) => (line ? [{ line, of: String(i) }] : [])),
}));
const wrong = computed<number[]>((before) =>
  isNow.value ? [...new Set(problems.value.flatMap(({ line, also }) => [line, also]).filter(Boolean))] : (before ?? []),
);

const variables = useLoad(() => getVariables(props.template.id));
const snippets = useLoad(getSnippets);
onMounted(() => {
  void variables.load();
  void snippets.load();
});
const told = computed(() => variables.data.value ?? {});
const names = computed(() => new Set([...Object.keys(VARIABLES), ...Object.keys(told.value)]));
const offered = computed(() => {
  const placed = props.file.format.data.value?.placed ?? [];
  const { format } = draft.value;
  return (snippets.data.value ?? []).filter(
    ({ name, format: its, for_windows }) =>
      (its === format || its === "any") && !for_windows && !placed.includes(slug(name)),
  );
});

// Which machines have their own of something, in a few words.
function who(variable: string): string {
  const all = props.template.written_for.map(({ name }) => name);
  const have = all.filter((name) => told.value[variable]?.some(({ machines }) => machines.includes(name)));
  if (!have.length) return "";
  if (have.length === all.length && all.length > 1) return `Each of the ${all.length} machines has its own`;
  return `${some(have)} ${have.length === 1 ? "has its" : "have their"} own`;
}

const lookOf = (section: string): Look => lookOfSection(draft.value.format, section);

// ---- what could be in it, for the field that finds it

// The setting of a format that has snippets to choose.
const runs = computed(() =>
  view.value?.settings.find(({ ways }) => ways[0]!.fields.some(({ type }) => type === "snippets")),
);
const hits = computed((): Hit[] => {
  const now = view.value;
  if (!now) return [];
  const settings = hitsFor(now, now.body.split("\n"), lookOf);
  const nests = draft.value.format !== "any" && FORMATS[draft.value.format].nests;
  const pieces = nests && !runs.value ? [] : offered.value;
  const included = includesIn(now.body);
  const look = lookOf(runs.value?.section.id ?? "");
  const all = [...settings, ...hitsIn(pieces, "Snippets", look, ({ name }) => included.get(slug(name)))];
  return props.may ? all : all.filter(({ line }) => line);
});

// ---- which part is being read, for the list at the left

const ALL = ""; // the one that there is where a file is not cut
const REST = "+"; // what no part has a place for
interface Entry {
  key: string;
  title: string;
  wrong: number;
}
const entries = computed((): Entry[] => {
  if (way.value === "machine") return (sent.value?.parts ?? []).filter(isNamed).map((part) => ({ ...part, wrong: 0 }));
  const all = (view.value?.parts ?? []).filter(isNamed).map((part) => ({ ...part, wrong: part.problems.length }));
  return hasRest.value && way.value === "file"
    ? [...all, { key: REST, title: "More settings", wrong: view.value!.amiss.length }]
    : all;
});
// Nobody has to be taken to how the file begins.
const isNamed = ({ section }: { section: string }, i: number): boolean => i > 0 || !!section;
const hasRest = computed(
  () => props.may && !!view.value && (view.value.rest.length > 0 || view.value.amiss.length > 0),
);
const rest = computed(() => Map.groupBy(view.value?.rest ?? [], ({ section }) => section));

const here = ref("");
const page = useTemplateRef("page");
const nav = useTemplateRef("nav");
const covered = (): number => Number.parseFloat(getComputedStyle(page.value!).scrollMarginTop) || 0;
let until = 0; // whoever asked for a part is told that one, also where the page cannot go far enough
function stayAt(key: string): void {
  here.value = key;
  until = performance.now() + 400;
}
function look(): void {
  if (performance.now() < until) return;
  const line = covered() + 90;
  const above = tops().findLast(([, top]) => top < line);
  here.value = above?.[0] ?? entries.value[0]?.key ?? "";
}
// How far down in the window each part begins. As code, nothing stands there that would say so.
function tops(): [key: string, top: number][] {
  if (way.value === "code")
    return (view.value?.parts ?? []).map((part) => [part.key, editor.value?.topOf(startOf(part)) ?? 0]);
  const heads = [...page.value!.querySelectorAll<HTMLElement>("[data-part]")];
  return heads.map((head) => [head.dataset.part!, head.getBoundingClientRect().top]);
}
onMounted(() => window.addEventListener("scroll", look, { passive: true }));
onBeforeUnmount(() => window.removeEventListener("scroll", look));
// On a narrow page the list is a row that goes along.
watch(here, async () => {
  await nextTick();
  const at = nav.value?.querySelector<HTMLElement>("[aria-current]");
  if (at && nav.value!.scrollWidth > nav.value!.clientWidth)
    nav.value!.scrollLeft = at.offsetLeft - (nav.value!.clientWidth - at.offsetWidth) / 2;
});

const startOf = (part: Part): number => props.file.now(part).from;
function toPart(key: string): void {
  stayAt(key);
  const part = byKey.value.get(key);
  if (way.value !== "machine" && part) editor.value?.goTo(startOf(part), "start");
  else page.value?.querySelector(`[data-part="${CSS.escape(key)}"]`)?.scrollIntoView();
}
async function toLine(line: number): Promise<void> {
  await toFile();
  if (way.value === "file") {
    const row = rowAt({ line });
    if (row) return editRow(row);
    const part = view.value?.parts.find((one) => isIn(one, line));
    if (part) reveal(part.key); // because no field is about it
    await nextTick();
  }
  editor.value?.goTo(line);
}
async function toFile(): Promise<void> {
  if (way.value === "machine") way.value = asCode.value ? "code" : "file";
  await nextTick();
}
// Whoever turns from one way to the other goes on reading where they were.
watch(way, async (now) => {
  if (now !== "machine") asCode.value = now === "code";
  const at = here.value;
  asked.value = undefined;
  await nextTick();
  if (at && at !== entries.value[0]?.key) toPart(at);
});

// ---- a part as its fields, or as its lines

const canEdit = ({ rows, missing }: Part): boolean => props.may && (rows.length > 0 || missing.length > 0);
const inLines = ref<string[]>([]); // the parts that somebody wants that way
const forms = computed<string[]>((before) => {
  const all = asCode.value ? [] : (view.value?.parts ?? []).filter(canEdit).map(({ key }) => key);
  const now = all.filter((key) => !inLines.value.includes(key));
  return before && before.join("\n") === now.join("\n") ? before : now;
});
function reveal(key: string): void {
  if (!inLines.value.includes(key)) inLines.value = [...inLines.value, key];
}

const FOUND_MS = 1_800;
// drawn is the form of a part, which there is only once it is in sight.
async function drawn(part: Part): Promise<HTMLElement | undefined> {
  const top = editor.value?.slot("form", part.key)?.getBoundingClientRect().top ?? -1;
  if (top < covered() || top > window.innerHeight) editor.value?.goTo(startOf(part), "start");
  return editor.value?.drawn("form", part.key);
}
// edit has a part as its fields, and the keyboard in one of them.
async function edit(key: string, row?: string): Promise<void> {
  const part = byKey.value.get(key);
  if (!part) return;
  stayAt(key);
  inLines.value = inLines.value.filter((one) => one !== key);
  await nextTick();
  const form = await drawn(part);
  if (!form) return;
  const at = row ? form.querySelector<HTMLElement>(`[data-setting="${CSS.escape(row)}"]`) : null;
  const folded = at?.closest("details");
  if (folded) folded.open = true;
  at?.classList.add("nb-setting-found");
  window.setTimeout(() => at?.classList.remove("nb-setting-found"), FOUND_MS);
  await toField(at ?? form, at ? undefined : form.querySelector("h2"));
}
// toField has the keyboard in the first field of something, or in what else there is for it (instead).
async function toField(of: HTMLElement, instead?: HTMLElement | null): Promise<void> {
  const field =
    instead ?? of.querySelector("label")?.control ?? of.querySelector<HTMLElement>("input, select, textarea");
  field?.focus({ preventScroll: true });
  if (field instanceof HTMLInputElement) field.select(); // as for whoever comes to it by the keyboard
  await toSight(of.closest<HTMLElement>(".nb-setting") ?? of);
}
// What is above moves a little while CodeMirror finds out how high it is.
async function toSight(element: HTMLElement): Promise<void> {
  for (let tries = 0, before = NaN; tries < 12; tries++) {
    element.scrollIntoView({ block: "nearest" });
    await new Promise((go) => requestAnimationFrame(go));
    const { top } = element.getBoundingClientRect();
    if (top === before) return;
    before = top;
  }
}
async function editRow(row: string): Promise<void> {
  await nextTick(); // what was put in a moment ago is a part of the page then
  const part = partOf(view.value, row);
  if (!part) return; // somebody has taken it out again meanwhile
  if (way.value !== "code") return edit(part.key, row);
  editor.value?.write(props.file.now(partsRows.value.get(row)!.said.lines[0]!).from);
}
// What cannot be an answer is not in the file. Whoever saves it, or wants to see it as code, is taken there first.
async function toWrong(keys = forms.value): Promise<boolean> {
  await props.file.settled();
  const wrongIn = (key: string) => editor.value?.slot("form", key)?.querySelector<HTMLElement>(".is-invalid");
  const key = keys.find(wrongIn);
  if (!key) return false;
  await toFile();
  await drawn(byKey.value.get(key)!);
  const bad = wrongIn(key)!;
  await toField(bad.closest<HTMLElement>(".nb-setting-row")!, bad.matches("input, select") ? bad : undefined);
  return true;
}
defineExpose({ toWrong });
async function toLines(key: string): Promise<void> {
  if (await toWrong([key])) return;
  const above = (editor.value?.slot("form", key)?.getBoundingClientRect().top ?? 0) < covered();
  reveal(key);
  await nextTick();
  if (above) editor.value?.goTo(startOf(byKey.value.get(key)!), "start");
  const head = await editor.value?.drawn("head", key);
  head?.querySelector<HTMLElement>("button")?.focus({ preventScroll: true });
}
const said = ref(""); // to whoever cannot see it go in
async function add(directive: string): Promise<void> {
  await toFile();
  try {
    const row = await props.file.add(directive);
    await nextTick();
    said.value = `${partsRows.value.get(row)?.setting.name ?? "It"} is in the file now.`;
    await editRow(row);
  } catch (e) {
    toasts.failed("The file is as it was.", errorMessage(e));
  }
}
const mend = (problem: Problem): Promise<void> => (problem.fix ? props.file.mend(problem) : add(problem.mend));

// A snippet runs with the others, after the install. In a file that Netboot knows nothing of, it goes where the cursor is.
const BY_HAND = "What runs there is written by hand. Put the snippet in yourself, or use the fields instead.";
async function include(name: string): Promise<void> {
  const setting = runs.value;
  if (!setting) return editor.value?.goTo(editor.value.insert(lineOf(name)));
  const field = setting.ways[0]!.fields.find(({ type }) => type === "snippets")!.name;
  try {
    await props.file.ready();
    const row = view.value!.rows.find((one) => one.setting.id === setting.id);
    const words = row?.said.values?.[field];
    if (!row) return await editRow(await props.file.add(setting.id, { [field]: lineOf(name) }));
    if (words === undefined) toasts.failed("The file is as it was.", BY_HAND);
    else if (!includesIn(words).has(slug(name)))
      await props.file.change(row.key, setting.id, { [field]: `${words}\n${lineOf(name)}`.trim() });
    await editRow(row.key);
  } catch (e) {
    toasts.failed("The file is as it was.", errorMessage(e));
  }
}
async function pick({ row, setting, snippet, line }: Hit): Promise<void> {
  await toFile();
  if (snippet) await include(snippet);
  else if (row && canEdit(partOf(view.value, row.key)!)) await editRow(row.key);
  else if (row) editor.value?.goTo(line!);
  else await add(setting!.ways[0]!.id);
}

// ---- the words

const asked = shallowRef<Asked>();
const firstWords = (note: number): string => {
  const at = view.value?.notes[note];
  if (!at) return "";
  const { from, to } = props.file.now(at);
  const lines = draft.value.body.split("\n").slice(from - 1, to);
  const words = lines.map((line) => line.replace(/^[\s#]+|^\s*<!--+|--+!?>\s*$|^\s*#}|{#/g, "").trim());
  return words.filter((one) => /[a-z]/i.test(one) && one !== "cloud-config").join(" ");
};
// What is missing has no line. It is said at the head of the part that it belongs in.
const lost = (key: string): Problem[] =>
  (key === ALL ? problems.value : (byKey.value.get(key)?.problems ?? [])).filter(({ line }) => !line);
// The fields of a setting are no help with a text that cannot be read.
const rowAt = ({ line }: Pick<Problem, "line">): string | undefined =>
  known.value?.reading.unreadable ? undefined : view.value?.rows.find((row) => isOf(row, line))?.key;

const WAYS = [
  { value: "file" as const, name: "The file" },
  { value: "code" as const, name: "As code" },
  { value: "machine" as const, name: "What a machine gets" },
];
</script>

<template>
  <div ref="page" class="nb-cut-page">
    <div class="nb-cut-tools">
      <SettingFinder
        :hits="hits"
        :label="`${may ? 'Find or add' : 'Find'} a ${view?.settings.length === 0 ? 'snippet' : 'setting'}`"
        @pick="pick"
      />
      <BaseSegments v-model="way" label="What is shown" :segments="may ? WAYS : WAYS.slice(0, 2)" />
      <template v-if="way === 'machine'">
        <select v-model="machine" class="form-select" aria-label="Which machine">
          <option v-for="one in template.written_for" :key="one.id" :value="one.id">{{ one.name }}</option>
          <option :value="0">An example</option>
        </select>
        <CopyButton :value="sent?.text ?? ''" />
      </template>
    </div>
    <BaseNote v-if="file.error.value || file.format.error.value" tone="danger" role="alert">
      {{ file.error.value || file.format.error.value }}
    </BaseNote>
    <div class="nb-cut-parts" :class="{ 'nb-cut-alone': entries.length < 2 }">
      <nav v-if="entries.length > 1" ref="nav" class="nb-cut-list" aria-label="Parts of the file">
        <button
          v-for="entry in entries"
          :key="entry.key"
          type="button"
          :aria-current="here === entry.key ? 'true' : undefined"
          @click="toPart(entry.key)"
        >
          <span>{{ entry.title }}</span>
          <em v-if="entry.wrong" class="nb-count" :title="`${entry.wrong} to look at`">{{ entry.wrong }}</em>
        </button>
      </nav>
      <div>
        <CutEditor
          v-if="cut"
          ref="editor"
          v-model="draft.body"
          :class="{ 'd-none': way === 'machine' }"
          label="What is in the file"
          :format="draft.format"
          :fixed="!may"
          :cut="cut"
          :problems="atLines"
          :changed="news"
          :wrong="wrong"
          :names="names"
          :forms="forms"
          @ask="(about) => (asked = about)"
          @reveal="reveal"
        >
          <template #head="{ of }">
            <header class="nb-cut-head" :data-part="of">
              <template v-if="byKey.get(of)">
                <BaseSquare v-bind="lookOf(byKey.get(of)!.section)" />
                <h2>{{ byKey.get(of)!.title }}</h2>
                <div v-if="canEdit(byKey.get(of)!)">
                  <button
                    type="button"
                    class="btn btn-sm btn-soft"
                    :aria-label="`${byKey.get(of)!.title} as fields`"
                    @click="edit(of)"
                  >
                    <i class="bi bi-ui-checks" aria-hidden="true"></i>As fields
                  </button>
                </div>
              </template>
              <ProblemNote v-for="problem in lost(of)" :key="problem.title" :problem="problem">
                <button v-if="may" type="button" class="btn btn-sm btn-soft" @click="mend(problem)">Add it</button>
              </ProblemNote>
            </header>
          </template>
          <template #form="{ of }">
            <PartForm
              v-if="byKey.get(of)"
              :part="byKey.get(of)!"
              :look="lookOf(byKey.get(of)!.section)"
              :file="file"
              :text="draft.body"
              :who="who"
              :snippets="offered"
              @lines="toLines(of)"
              @add="add"
              @ask="(about) => (asked = about)"
              @go-to="editRow"
            />
          </template>
          <template #foot="{ of }">
            <footer class="nb-cut-foot">
              <div v-if="may && byKey.get(of)?.missing.length" class="nb-cut-adds">
                <button
                  v-for="one in byKey.get(of)!.missing"
                  :key="one.id"
                  type="button"
                  :title="one.ways[0]!.description"
                  @click="add(one.ways[0]!.id)"
                >
                  <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ one.name }}
                </button>
              </div>
            </footer>
          </template>
          <template #note="{ of }">
            <button type="button" class="nb-cut-note" @click="editor?.unfold(Number(of))">
              <i class="bi bi-chevron-right" aria-hidden="true"></i><span>{{ firstWords(Number(of)) }}</span>
            </button>
          </template>
          <template #fold="{ of }">
            <button type="button" class="nb-cut-label nb-cut-label-fold" @click="editor?.fold(Number(of))">
              Fold<i class="bi bi-chevron-up" aria-hidden="true"></i>
            </button>
          </template>
          <template #label="{ of }">
            <component
              :is="may ? 'button' : 'span'"
              v-for="row in of.split('\n')"
              :key="row"
              class="nb-cut-label"
              :type="may ? 'button' : undefined"
              @click="may && editRow(row)"
              ><span v-if="may" class="visually-hidden">Change: </span>{{ partsRows.get(row)?.setting.name
              }}<i v-if="may" class="bi bi-pencil" aria-hidden="true"></i
            ></component>
          </template>
          <template #problem="{ of }">
            <ProblemNote v-if="problems[Number(of)]" :problem="problems[Number(of)]!">
              <template v-if="may">
                <button
                  v-if="problems[Number(of)]!.fix || problems[Number(of)]!.mend"
                  type="button"
                  class="btn btn-sm btn-soft"
                  @click="mend(problems[Number(of)]!)"
                >
                  Put it right
                </button>
                <button
                  v-else-if="way === 'file' && rowAt(problems[Number(of)]!)"
                  type="button"
                  class="btn btn-sm btn-soft"
                  @click="editRow(rowAt(problems[Number(of)]!)!)"
                >
                  Change it
                </button>
              </template>
            </ProblemNote>
          </template>
        </CutEditor>
        <section v-else class="card nb-ghosts nb-cut-wait">
          <p class="visually-hidden" role="status">Reading the file</p>
        </section>
        <section v-if="hasRest && way === 'file'" class="card nb-cut-rest" :data-part="REST">
          <header class="nb-cut-head">
            <BaseSquare icon="plus-lg" colour="slate" />
            <h2>More settings</h2>
            <ProblemNote v-for="problem in view!.amiss" :key="problem.title" :problem="problem">
              <button v-if="problem.mend" type="button" class="btn btn-sm btn-soft" @click="mend(problem)">
                Add it
              </button>
            </ProblemNote>
          </header>
          <div v-for="[section, settings] in rest" :key="section.id">
            <h3>{{ section.label }}</h3>
            <div class="nb-cut-adds">
              <button
                v-for="one in settings"
                :key="one.id"
                type="button"
                :title="one.ways[0]!.description"
                @click="add(one.ways[0]!.id)"
              >
                <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ one.name }}
              </button>
            </div>
          </div>
        </section>
        <SentFile
          v-if="way === 'machine'"
          ref="sent"
          :template="template"
          :written="draft"
          :machine="machine"
          @ask="(about) => (asked = about)"
          @go-to="toLine"
        />
      </div>
    </div>
    <AskedCard
      v-if="asked"
      v-model="asked"
      :told="told"
      :machines="template.written_for"
      :snippets="snippets.data.value ?? []"
      :text="draft.body"
    />
    <p class="visually-hidden" role="status">{{ said }}</p>
  </div>
</template>

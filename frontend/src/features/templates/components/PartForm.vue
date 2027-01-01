<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from "vue";

import BaseSquare from "@/components/BaseSquare.vue";
import type { Look } from "@/content/sections";
import type { Problem, Snippet } from "@/features/templates/api";
import type { Asked } from "@/features/templates/asked";
import DiskPicture from "@/features/templates/components/DiskPicture.vue";
import LinesField from "@/features/templates/components/LinesField.vue";
import ProblemNote from "@/features/templates/components/ProblemNote.vue";
import SaidText from "@/features/templates/components/SaidText.vue";
import SettingRow from "@/features/templates/components/SettingRow.vue";
import type { AnswerFile } from "@/features/templates/composables/useAnswerFile";
import { cutOf } from "@/features/templates/disk";
import { isOf, isPlain, type Part, type Row, type Setting } from "@/features/templates/settings";
import { whereOf } from "@/features/templates/words";

// A part of a file as its fields: all that it says, what else it could say, and what was written by hand. Whatever is
// written here is in the file at once.
const props = defineProps<{
  part: Part;
  look: Look;
  file: AnswerFile;
  text: string; // of the file, as it is
  who: (variable: string) => string;
  snippets: Snippet[];
}>();
const emit = defineEmits<{
  lines: []; // somebody wants to see these instead
  add: [directive: string];
  ask: [about: Asked];
  goTo: [row: string];
}>();
const form = useTemplateRef("form");

// ---- what it has

interface Shown {
  setting: Setting;
  row?: Row;
  where: string; // when it holds, if that is not for all machines
}

// A switch that is turned off stays where it is, to be turned on again.
const off = ref<{ setting: Setting; after?: string }[]>([]);
watch(props.file.times, () => (off.value = []));
const shown = computed(() => {
  const all: Shown[] = props.part.rows.map((row) => ({
    row,
    setting: row.setting,
    where: row.said.within ? whereOf(row.said.within) : "",
  }));
  for (const { setting, after } of off.value) {
    if (all.some((one) => one.setting.id === setting.id)) continue;
    all.splice(all.findIndex(({ row }) => row?.key === after) + 1, 0, { setting, where: "" });
  }
  return all;
});

// Several that were only on when it was opened stand together, folded away. Whatever is added later has its own place.
const plain = shown.value.filter(({ setting, where }) => isPlain(setting) && !where).map(({ setting }) => setting.id);
const together = plain.length > 2 && plain.length < shown.value.length ? plain : [];
const folded = computed(() => shown.value.filter(({ setting }) => together.includes(setting.id)));
const inSight = computed(() => {
  const groups: { where: string; all: Shown[] }[] = [];
  for (const one of shown.value) {
    if (together.includes(one.setting.id)) continue;
    const last = groups.at(-1);
    if (last?.where === one.where) last.all.push(one);
    else groups.push({ where: one.where, all: [one] });
  }
  return groups;
});
const folds = computed(() => {
  const without = folded.value.filter(({ row }) => !row).length;
  const names = folded.value.map(({ setting: { name } }) => name.replace(/^[A-Z](?=[a-z])/, (a) => a.toLowerCase()));
  return { how: without ? `${without} of them off` : "all on", names: names.join(", ") };
});

// The same answer has one field, at the first setting that asks for it.
const shared = computed(() => {
  const seen = new Set<string>();
  return new Map(
    props.part.rows.map(({ key, way }) => {
      const before = [...seen];
      for (const field of way.fields) if (field.shared) seen.add(field.name);
      return [key, before];
    }),
  );
});
const twice = ({ setting }: Shown): boolean => props.part.rows.filter((row) => row.setting === setting).length > 1;
const goes = (one: Shown): boolean =>
  !!one.row && !isPlain(one.setting) && (!one.row.way.required || one.setting.ways[0]!.repeatable || twice(one));
const missing = computed(() =>
  props.part.missing.filter(({ id }) => !off.value.some(({ setting }) => setting.id === id)),
);
const disk = computed(() => cutOf(props.part.rows));

const wrongIn = ({ row }: Shown) => (row ? props.part.problems.filter(({ line }) => line && isOf(row, line)) : []);
const wrong = computed(() =>
  props.part.problems.filter(({ line }) => !line || !props.part.rows.some((row) => isOf(row, line))),
);

// Nobody has to look for what is wrong in there.
const isWrong = computed(() => folded.value.some((one) => wrongIn(one).length));
const unfolded = ref(isWrong.value);
watch(isWrong, (now) => (unfolded.value ||= now));

// ---- what is done with it

const mend = (problem: Problem): void => void (problem.fix ? props.file.mend(problem) : emit("add", problem.mend));
async function turn({ setting, row }: Shown, on: boolean): Promise<void> {
  if (on) return void (await props.file.add(setting.ways[0]!.id));
  const after = props.part.rows[props.part.rows.indexOf(row!) - 1]?.key;
  await props.file.takeOut(row!.key);
  if (isPlain(setting)) return void off.value.push({ setting, after });
  // Whoever took it out by the keyboard goes on where it can be put in again.
  await nextTick();
  form.value?.querySelector<HTMLElement>(`[data-add="${setting.id}"]`)?.focus({ preventScroll: true });
}
const keyOf = ({ setting, row }: Shown): string =>
  `${props.file.times.value} ${isPlain(setting) ? setting.id : row!.key}`;

const changed = computed(() => props.file.isChanged(props.part));
function back(): void {
  props.file.putBack(props.part);
  form.value?.querySelector("h2")?.focus({ preventScroll: true }); // because the button goes
}
</script>

<template>
  <form ref="form" class="nb-cut-form" novalidate :aria-label="part.title" :data-part="part.key" @submit.prevent>
    <header class="nb-cut-head">
      <BaseSquare :icon="look.icon" :colour="look.colour" />
      <h2 tabindex="-1">{{ part.title }}</h2>
      <div>
        <button v-if="changed" type="button" class="btn btn-sm btn-soft" @click="back">Put it back</button>
        <button type="button" class="btn btn-sm btn-soft" :aria-label="`${part.title} as code`" @click="emit('lines')">
          <i class="bi bi-code-slash" aria-hidden="true"></i>As code
        </button>
      </div>
    </header>
    <div class="nb-cut-fields">
      <ProblemNote v-for="problem in wrong" :key="problem.title" :problem="problem">
        <button v-if="problem.fix || problem.mend" type="button" class="btn btn-sm btn-soft" @click="mend(problem)">
          {{ problem.fix ? "Put it right" : "Add it" }}
        </button>
      </ProblemNote>
      <DiskPicture v-if="disk" :pieces="disk" />
      <template v-for="(group, i) in inSight" :key="i">
        <p v-if="group.where" class="nb-cut-where">
          <i class="bi bi-signpost-split" aria-hidden="true"></i
          ><span><SaidText :words="group.where" @ask="(about) => emit('ask', about)" /></span>
        </p>
        <SettingRow
          v-for="one in group.all"
          :key="keyOf(one)"
          :setting="one.setting"
          :row="one.row"
          :file="file"
          :text="text"
          :goes="goes(one)"
          :hides="shared.get(one.row?.key ?? '') ?? []"
          :problems="wrongIn(one)"
          :who="who"
          :snippets="snippets"
          :turn="(on) => turn(one, on)"
          @ask="(about) => emit('ask', about)"
          @mend="mend"
        />
      </template>
      <details
        v-if="folded.length"
        class="nb-cut-folded"
        :open="unfolded"
        @toggle="({ target }) => (unfolded = (target as HTMLDetailsElement).open)"
      >
        <summary>
          <span
            ><b>{{ folded.length }} more, {{ folds.how }}:</b> {{ folds.names }}</span
          ><i class="bi bi-chevron-down" aria-hidden="true"></i>
        </summary>
        <SettingRow
          v-for="one in folded"
          :key="keyOf(one)"
          :setting="one.setting"
          :row="one.row"
          :file="file"
          :text="text"
          :goes="false"
          :hides="[]"
          :problems="wrongIn(one)"
          :who="who"
          :snippets="snippets"
          :turn="(on) => turn(one, on)"
          @ask="(about) => emit('ask', about)"
          @mend="mend"
        />
      </details>
      <div v-if="part.byHand.length" class="nb-cut-mine">
        <p><b>Written by hand</b> No setting here knows these, and they stay as they are.</p>
        <LinesField
          v-for="(lines, i) in part.byHand"
          :key="`${file.times.value} ${i}`"
          :text="text"
          :lines="file.now(lines)"
          label="Written by hand"
          @write="file.write"
        />
      </div>
      <p v-for="row in part.goes" :key="row.key" class="nb-cut-goes">
        Some lines here belong to “{{ row.setting.name }}”, in another part.
        <button type="button" class="btn btn-sm btn-soft" @click="emit('goTo', row.key)">Go there</button>
      </p>
      <div v-if="missing.length" class="nb-cut-adds">
        <button
          v-for="one in missing"
          :key="one.id"
          type="button"
          :title="one.ways[0]!.description"
          :data-add="one.id"
          @click="emit('add', one.ways[0]!.id)"
        >
          <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ one.name }}
        </button>
      </div>
    </div>
  </form>
</template>

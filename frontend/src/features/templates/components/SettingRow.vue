<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId } from "vue";

import { errorMessage } from "@/api/http";
import type { Problem, Snippet, Values } from "@/features/templates/api";
import type { Asked } from "@/features/templates/asked";
import LinesField from "@/features/templates/components/LinesField.vue";
import ProblemNote from "@/features/templates/components/ProblemNote.vue";
import SaidText from "@/features/templates/components/SaidText.vue";
import SettingField from "@/features/templates/components/SettingField.vue";
import type { AnswerFile } from "@/features/templates/composables/useAnswerFile";
import { isPlain, type Row, type Setting } from "@/features/templates/settings";
import { useToastsStore } from "@/stores/toasts";

// A setting of a file: its name, what it is, to be changed where it stands, and what it is for. One that is only there or
// not is a switch, and stays when it is turned off. Where there is room, what it is for stands beside it, and otherwise
// behind a question mark.
const props = defineProps<{
  setting: Setting;
  row?: Row; // nothing while it is turned off
  file: AnswerFile;
  text: string; // of the file, as it is
  goes: boolean; // it can be taken out
  hides: string[]; // fields that another setting has already, whose answer is the same
  problems: Problem[];
  who: (variable: string) => string;
  snippets: Snippet[];
  turn: (on: boolean) => Promise<void>; // has the file say it, or not
}>();
const emit = defineEmits<{ ask: [about: Asked]; mend: [problem: Problem] }>();
const toasts = useToastsStore();

const id = useId();
const told = ref(false);
const way = computed(() => props.row?.way ?? props.setting.ways[0]!);
const values = computed(() => props.row?.said.values);

const fields = computed(() => {
  const all = values.value;
  if (!all) return [];
  return way.value.fields.filter(({ name, when, shared }) => {
    const asked = Object.entries(when ?? {}).every(([other, answer]) => all[other] === answer);
    return asked && !(shared && props.hides.includes(name));
  });
});
// A setting with one field needs no other name than its own, but where that says what being on means.
const alone = computed(
  () => props.setting.ways.length < 2 && fields.value.length === 1 && fields.value[0]!.type !== "boolean",
);
const headed = computed(
  () =>
    !fields.value.length ||
    (!alone.value && (props.setting.ways.length > 1 || fields.value[0]!.label !== props.setting.name)),
);

const change = (more: Values, directive = way.value.id): Promise<void> =>
  props.file.change(props.row!.key, directive, more);
const refused = ref("");
async function choose(event: Event): Promise<void> {
  const select = event.target as HTMLSelectElement;
  refused.value = "";
  try {
    await change({}, select.value);
  } catch (e) {
    refused.value = errorMessage(e);
    select.value = way.value.id;
  }
}
async function attempt(what: Promise<void>, box?: HTMLInputElement): Promise<void> {
  try {
    await what;
  } catch (e) {
    toasts.failed("The file is as it was.", errorMessage(e));
    if (box) box.checked = !!props.row;
  }
}
</script>

<template>
  <div class="nb-setting" :class="{ 'nb-setting-told': told }" :data-setting="row?.key">
    <div class="nb-setting-rows">
      <div
        v-if="headed"
        class="nb-setting-row"
        :class="{ 'nb-setting-short': isPlain(setting) || setting.ways.length < 2 }"
      >
        <span class="nb-setting-name">
          <label :for="id">{{ setting.name }}</label>
          <button
            type="button"
            class="nb-why"
            :aria-expanded="told"
            :aria-label="`About ${setting.name}`"
            @click="told = !told"
          >
            <i class="bi bi-question-circle" aria-hidden="true"></i>
          </button>
        </span>
        <div v-if="setting.ways.length > 1">
          <select :id="id" class="form-select" :class="{ 'is-invalid': refused }" :value="way.id" @change="choose">
            <option v-for="one in setting.ways" :key="one.id" :value="one.id">{{ one.label }}</option>
          </select>
          <small v-if="refused" class="nb-setting-wrong" role="alert">{{ refused }}</small>
          <small v-else-if="way.hint">{{ way.hint }}</small>
        </div>
        <div v-else-if="isPlain(setting)" class="form-check form-switch">
          <input
            :id="id"
            type="checkbox"
            role="switch"
            class="form-check-input"
            :checked="!!row"
            @change="({ target }) => attempt(turn(!row), target as HTMLInputElement)"
          />
        </div>
        <span v-else-if="way.hint" class="nb-setting-says">{{ way.hint }}</span>
      </div>
      <SettingField
        v-for="(field, i) in fields"
        :key="`${way.id} ${field.name}`"
        :field="field"
        :name="alone ? setting.name : field.label"
        :value="values?.[field.name]"
        :put="(value) => change({ [field.name]: value })"
        :who="who"
        :snippets="snippets"
        @ask="(about) => emit('ask', about)"
      >
        <button
          v-if="!i && !headed"
          type="button"
          class="nb-why"
          :aria-expanded="told"
          :aria-label="`About ${setting.name}`"
          @click="told = !told"
        >
          <i class="bi bi-question-circle" aria-hidden="true"></i>
        </button>
      </SettingField>
      <div v-if="row && !values" class="nb-setting-lines">
        <p>
          It is written in a way that has no fields here.
          <button type="button" class="btn btn-sm btn-soft" @click="attempt(change({}))">
            {{ way.fields.length ? "Use the fields instead" : "Have it as usual" }}
          </button>
        </p>
        <LinesField
          v-for="(lines, i) in row.said.lines"
          :key="i"
          :text="text"
          :lines="file.now(lines)"
          :label="setting.name"
          @write="file.write"
        />
      </div>
    </div>
    <p class="nb-setting-about"><SaidText :words="way.description" @ask="(about) => emit('ask', about)" /></p>
    <button
      v-if="goes"
      type="button"
      class="nb-round nb-setting-out"
      :aria-label="`Take ${setting.name} out`"
      title="Take it out of the file"
      @click="attempt(turn(false))"
    >
      <i class="bi bi-x-lg" aria-hidden="true"></i>
    </button>
    <ProblemNote v-for="problem in problems" :key="problem.title" :problem="problem">
      <button
        v-if="problem.fix || problem.mend"
        type="button"
        class="btn btn-sm btn-soft"
        @click="emit('mend', problem)"
      >
        Put it right
      </button>
    </ProblemNote>
  </div>
</template>

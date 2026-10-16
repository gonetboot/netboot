<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from "vue";
import { useRouter, type RouteLocationRaw } from "vue-router";

import AskBeforeLeaving from "@/components/AskBeforeLeaving.vue";
import type { Change } from "@/components/AskWindow.vue";
import BaseChip from "@/components/BaseChip.vue";
import BaseMenu from "@/components/BaseMenu.vue";
import MenuItem from "@/components/MenuItem.vue";
import PageHero from "@/components/PageHero.vue";
import SaveBar from "@/components/SaveBar.vue";
import { useAction } from "@/composables/useAction";
import { useNow } from "@/composables/useNow";
import { pictureOf } from "@/content/formats";
import { getStarterText, type FileInFull, type Kind, type Problem } from "@/features/templates/api";
import AboutFile from "@/features/templates/components/AboutFile.vue";
import CopyFile from "@/features/templates/components/CopyFile.vue";
import DeleteFile from "@/features/templates/components/DeleteFile.vue";
import FileInUse from "@/features/templates/components/FileInUse.vue";
import FilePicture from "@/features/templates/components/FilePicture.vue";
import FileTile from "@/features/templates/components/FileTile.vue";
import SavedMeanwhile from "@/features/templates/components/SavedMeanwhile.vue";
import { DETAILS, type Writing } from "@/features/templates/composables/useWriting";
import { paintedAs, usedBy } from "@/features/templates/words";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";
import { pageOf } from "@/utils/pages";
import { ago } from "@/utils/time";
import { capital, count, listed } from "@/utils/words";

// The page of an answer file or of a snippet (kind): what it is, its text to write in, and at the side what helps with
// that, which goes into the slot. A slot named menu is for what only one of them has behind the ⋯.
const props = defineProps<{
  kind: Kind;
  file: FileInFull;
  about: string;
  writing: Writing;
  problems?: Problem[];
  wide?: boolean; // what is at the side takes half of the room
}>();
const emit = defineEmits<{ problems: [] }>(); // somebody wants to read about them

const router = useRouter();
const session = useSessionStore();
const toasts = useToastsStore();
const now = useNow();
const may = computed(() => session.can("operator"));

const { draft, changed, lines, what, fields, saving, save, undo, overtaken, saveOver } = props.writing;
const system = computed(() => ("system" in props.file ? pictureOf(props.file.format, props.file.system) : undefined));

const tile = useTemplateRef("tile");
const beside = useTemplateRef("beside");
defineExpose({ tile });

// On a phone they are under the file, and out of sight.
async function toProblems(): Promise<void> {
  emit("problems");
  await nextTick();
  beside.value?.focus();
}

// ---- whose text it is: that which Netboot came with, or somebody's own

const starter = ref<string>(); // the text of it, once somebody has asked for it
const chip = computed(() => {
  const { as_it_came } = props.file;
  const comes = lines.value.count ? draft.value.body === starter.value : as_it_came;
  const words = comes ? "As it came" : "Yours";
  return {
    words: comes === as_it_came ? words : `${words} once saved`,
    tone: comes ? undefined : ("primary" as const),
  };
});

const { run: fetchStarter, error: notFetched } = useAction(async () => {
  draft.value.body = starter.value = await getStarterText(props.file.starter);
});
async function startAgain(): Promise<void> {
  if (await fetchStarter())
    toasts.done("This is the starter’s text.", "Once it is saved, new versions of Netboot keep it up to date.");
  else toasts.failed("It is not here.", notFetched.value);
}

// ---- windows

const asked = ref<"about" | "copy" | "delete" | null>(null);
const needed = computed(() => ("included_by" in props.file ? props.file.included_by : usedBy(props.file)).length > 0);
watch(fields, (wrong) => {
  if (DETAILS.some((name) => wrong[name])) asked.value = "about";
});

const list = { name: "templates", query: props.kind === "snippet" ? { show: "snippets" } : undefined };

// What was written is in the copy, or goes with the file. Nobody has to be asked whether they leave it behind.
async function leave(to: RouteLocationRaw): Promise<void> {
  asked.value = null;
  undo();
  await nextTick();
  await router.push(to);
}

const lost = computed((): Change[] => {
  const { count: n, lines: which } = lines.value;
  const [first, last] = [which[0], which.at(-1)];
  const where = !first ? "" : first === last ? `On line ${first}.` : `Between line ${first} and line ${last}.`;
  const details = DETAILS.filter((name) => draft.value[name] !== props.file[name]).map((name) => `its ${name}`);
  const saved = ago(new Date(props.file.updated_at), now.value, true);
  return [
    ...(n
      ? [{ icon: "x-lg", what: `${count(n, "changed line")} ${n === 1 ? "is" : "are"} lost`, more: where, bad: true }]
      : []),
    ...(details.length
      ? [
          {
            icon: "x-lg",
            what: `${capital(listed(details))} ${details.length === 1 ? "stays as it was" : "stay as they were"}`,
            bad: true,
          },
        ]
      : []),
    { icon: "check-lg", what: "The saved file stays", more: `Machines go on being sent what was saved ${saved}.` },
  ];
});

// ---- the key that saves, which a browser has for keeping its page as a file

function pressed(event: KeyboardEvent): void {
  if (event.key.toLowerCase() !== "s" || !(event.ctrlKey || event.metaKey) || event.altKey || event.shiftKey) return;
  event.preventDefault();
  if (!document.querySelector("dialog[open]")) void save();
}
onMounted(() => window.addEventListener("keydown", pressed));
onBeforeUnmount(() => window.removeEventListener("keydown", pressed));
</script>

<template>
  <PageHero :title="file.name">
    <template #picture><FilePicture :kind="kind" :system="system" /></template>
    <template #chip>
      <BaseChip :tone="chip.tone">{{ chip.words }}</BaseChip>
    </template>
    {{ about }}
    <template v-if="may" #acts>
      <button type="button" class="btn btn-tile" @click="asked = 'about'">Details</button>
      <BaseMenu>
        <slot name="menu" />
        <MenuItem icon="files" @click="asked = 'copy'">Make a copy…</MenuItem>
        <MenuItem v-if="file.starter && !file.as_it_came" icon="arrow-counterclockwise" @click="startAgain">
          Start again from the starter
        </MenuItem>
        <hr class="dropdown-divider" />
        <MenuItem icon="trash3" bad @click="asked = 'delete'">Delete…</MenuItem>
      </BaseMenu>
    </template>
  </PageHero>
  <div class="nb-bench" :class="{ 'nb-bench-wide': wide }">
    <FileTile
      ref="tile"
      :kind="kind"
      :writing="writing"
      :saved-at="file.updated_at"
      :problems="problems"
      :fixed="!may"
      @problems="toProblems"
    />
    <aside ref="beside" class="nb-beside" tabindex="-1" aria-label="Beside the file"><slot /></aside>
  </div>
  <SaveBar v-if="changed" :busy="saving" @undo="undo" @save="save">You changed {{ what }}</SaveBar>
  <AskBeforeLeaving :unsaved="changed" :will="lost">
    You changed {{ file.name }}, and it is not saved.
    <template #picture><FilePicture :kind="kind" :system="system" size="xl" /></template>
  </AskBeforeLeaving>
  <AboutFile v-if="asked === 'about'" v-model="draft" :kind="kind" :file="file" :wrong="fields" @close="asked = null" />
  <CopyFile
    v-else-if="asked === 'copy'"
    :kind="kind"
    :system="system"
    :written="draft"
    :changed="changed"
    @close="asked = null"
    @added="(copy) => leave(pageOf(kind, copy))"
  />
  <FileInUse v-else-if="asked === 'delete' && needed" :file="file" @close="asked = null" />
  <DeleteFile
    v-else-if="asked === 'delete'"
    :kind="kind"
    :file="file"
    :system="system"
    @close="asked = null"
    @deleted="leave(list)"
  />
  <SavedMeanwhile
    v-if="overtaken"
    :name="file.name"
    :body="file.body"
    :painted-as="paintedAs(kind, file.format, file.body)"
    @close="overtaken = false"
    @theirs="undo"
    @mine="saveOver"
  />
</template>

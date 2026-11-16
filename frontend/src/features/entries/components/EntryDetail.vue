<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from "vue";
import { useRouter } from "vue-router";

import { ApiError } from "@/api/http";
import type { Sent } from "@/api/types";
import BaseChip from "@/components/BaseChip.vue";
import BaseField from "@/components/BaseField.vue";
import BaseMenu from "@/components/BaseMenu.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseTile from "@/components/BaseTile.vue";
import DraftForm from "@/components/DraftForm.vue";
import MenuItem from "@/components/MenuItem.vue";
import PageHero from "@/components/PageHero.vue";
import SelectField from "@/components/SelectField.vue";
import SentWindow from "@/components/SentWindow.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useDraft } from "@/composables/useDraft";
import { ARCHES, METHODS, type Method } from "@/content/methods";
import { changeEntry, getEntry, previewEntry, type EntryInFull } from "@/features/entries/api";
import AddEntry from "@/features/entries/components/AddEntry.vue";
import ChooseIcon from "@/features/entries/components/ChooseIcon.vue";
import DeleteEntry from "@/features/entries/components/DeleteEntry.vue";
import EntryFacts from "@/features/entries/components/EntryFacts.vue";
import EntryInUse from "@/features/entries/components/EntryInUse.vue";
import LoadFields from "@/features/entries/components/LoadFields.vue";
import UnattendedInstall from "@/features/entries/components/UnattendedInstall.vue";
import WhoBootsIt from "@/features/entries/components/WhoBootsIt.vue";
import { draftOf, requestOf } from "@/features/entries/draft";
import { boots } from "@/features/entries/words";
import { useSessionStore } from "@/stores/session";
import { lacking } from "@/utils/machines";
import { pageOf } from "@/utils/pages";
import { mergeVariables } from "@/utils/values";

const props = defineProps<{ entry: EntryInFull }>();
const emit = defineEmits<{ changed: [] }>();

const router = useRouter();
const session = useSessionStore();
const may = computed(() => session.can("operator"));

const about = computed(() => {
  const { arch, method } = props.entry;
  const what: Record<Method, string> = {
    linux: `Kernel and initrd, for ${arch}.`,
    wimboot: `Windows PE, for ${arch}.`,
    iso: "One image, read over the network like a disc.",
    ipxe: `A script of its own, for ${arch}.`,
  };
  return `${what[method]} ${boots(props.entry)}.`;
});

const form = useDraft(
  () => draftOf(props.entry),
  async (changes) => {
    const entry = await changeEntry(props.entry.id, requestOf(changes));
    emit("changed");
    return draftOf(entry);
  },
  { read: async () => draftOf(await getEntry(props.entry.id)), merge: { variables: mergeVariables } },
);
const { draft, fields } = form;
const methods = Object.entries(METHODS).map(([value, { name }]) => ({ value: value as Method, name }));
const arches = ARCHES.map((value) => ({ value, name: value }));

const asked = ref<"sent" | "copy" | "icon" | "delete" | null>(null);
const inUse = computed(() => props.entry.machines.length + props.entry.groups.length > 0);

// What a machine would be sent with what the fields have in them. What is wrong with one is said there, as when it is
// saved, and there is nothing to read.
const fieldset = useTemplateRef("fieldset");
async function preview(machine: number): Promise<Sent> {
  fields.value = {};
  try {
    return await previewEntry(props.entry.id, requestOf(draft.value), machine || undefined);
  } catch (e) {
    if (e instanceof ApiError) fields.value = e.fields;
    await nextTick();
    if (fieldset.value?.toWrong()) asked.value = null;
    throw e;
  }
}

function deleted(): void {
  form.undo(); // there is nothing left to save it to
  void router.push({ name: "boot-entries" });
}
</script>

<template>
  <PageHero :title="entry.name">
    <template #picture><SystemPicture :system="draft.icon" size="xl" /></template>
    <template #chip>
      <BaseChip v-if="entry.lacks.length" tone="warning" icon="exclamation-triangle-fill">Incomplete</BaseChip>
      <BaseChip v-else tone="success" icon="check-lg">Ready</BaseChip>
    </template>
    {{ about }}
    <template v-if="may" #acts>
      <button v-if="!entry.lacks.length" type="button" class="btn btn-tile" @click="asked = 'sent'">
        <i class="bi bi-eye" aria-hidden="true"></i>See what it sends
      </button>
      <BaseMenu>
        <MenuItem icon="copy" @click="asked = 'copy'">Make a copy…</MenuItem>
        <MenuItem icon="image" @click="asked = 'icon'">Choose another icon…</MenuItem>
        <hr class="dropdown-divider" />
        <MenuItem icon="trash3" bad @click="asked = 'delete'">Delete…</MenuItem>
      </BaseMenu>
    </template>
  </PageHero>
  <BaseNote v-if="entry.lacks.length" tone="warning">
    It {{ lacking(entry.lacks) }}. A machine that boots into it is sent to its own disk until it has
    {{ entry.method === "wimboot" ? "all of them" : "one" }}.
  </BaseNote>
  <DraftForm v-if="may" ref="fieldset" :of="form" :what="entry.name">
    <div class="grid">
      <div class="nb-stack g-col-12 g-col-lg-7">
        <BaseTile title="What it loads">
          <div class="nb-form">
            <SelectField
              v-model="draft.method"
              label="How it boots"
              :options="methods"
              :help="METHODS[draft.method].says"
              :wrong="fields.method"
            />
            <LoadFields v-model="draft" all :wrong="fields" />
          </div>
        </BaseTile>
        <WhoBootsIt :entry="entry" />
      </div>
      <div class="nb-stack g-col-12 g-col-lg-5">
        <BaseTile title="About it">
          <div class="nb-form grid">
            <BaseField v-model="draft.name" class="g-col-12" label="Name" autocapitalize="words" :wrong="fields.name" />
            <BaseField v-model="draft.slug" class="g-col-12 g-col-sm-7" label="Stored as" mono :wrong="fields.slug" />
            <SelectField
              v-model="draft.arch"
              class="g-col-12 g-col-sm-5"
              label="Architecture"
              :options="arches"
              :wrong="fields.arch"
            />
            <BaseField
              v-model="draft.description"
              class="g-col-12"
              label="Description"
              autocapitalize="sentences"
              placeholder="What it is for"
              :wrong="fields.description"
            />
          </div>
        </BaseTile>
        <UnattendedInstall v-model="draft" :entry="entry" :wrong="fields" />
      </div>
    </div>
    <template #picture><SystemPicture :system="draft.icon" size="lg" /></template>
  </DraftForm>
  <EntryFacts v-else :entry="entry" />
  <SentWindow
    v-if="asked === 'sent'"
    title="What a machine is sent"
    :read="preview"
    :machines="entry.machines"
    @close="asked = null"
  />
  <AddEntry
    v-else-if="asked === 'copy'"
    :of="entry"
    @close="asked = null"
    @added="(copy) => router.push(pageOf('boot-entry', copy))"
  />
  <ChooseIcon v-else-if="asked === 'icon'" v-model="draft.icon" @close="asked = null" />
  <EntryInUse v-else-if="asked === 'delete' && inUse" :entry="entry" @close="asked = null" />
  <DeleteEntry v-else-if="asked === 'delete'" :entry="entry" @close="asked = null" @deleted="deleted" />
</template>

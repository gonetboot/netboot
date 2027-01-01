<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import CardChoice from "@/components/CardChoice.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import SelectField from "@/components/SelectField.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useAction } from "@/composables/useAction";
import { ARCHES, METHODS, type Method } from "@/content/methods";
import { addEntry, type EntryInFull } from "@/features/entries/api";
import IconChoice from "@/features/entries/components/IconChoice.vue";
import LoadFields from "@/features/entries/components/LoadFields.vue";
import { draftOf, newDraft, requestOf } from "@/features/entries/draft";
import { useToastsStore } from "@/stores/toasts";
import { lacking } from "@/utils/machines";

// Adds an entry, or a copy of another one (of) with everything that this has.
const props = defineProps<{ of?: EntryInFull }>();
const emit = defineEmits<{ close: []; added: [entry: EntryInFull] }>();

const toasts = useToastsStore();

const draft = ref(props.of ? { ...draftOf(props.of), name: `${props.of.name} copy`, slug: "" } : newDraft());

const { run, busy, error, fields } = useAction(async () => {
  const entry = await addEntry(requestOf(draft.value));
  toasts.done(
    `${entry.name} is added.`,
    entry.lacks.length ? `It ${lacking(entry.lacks)}.` : "A machine can boot into it now.",
  );
  emit("added", entry);
  emit("close");
});

// A copy brings along what has no field here. What is wrong with that is said over them.
const FIELDS = ["name", "arch", "method", "kernel", "initrds", "files", "image", "script"];
const elsewhere = computed(() => {
  const all = Object.entries(fields.value);
  if (!all.length) return error.value;
  return all
    .filter(([field]) => !FIELDS.includes(field))
    .map(([, wrong]) => wrong)
    .join(" ");
});

const arches = ARCHES.map((value) => ({ value, name: value }));
const cards = Object.entries(METHODS).map(([value, method]) => ({ value: value as Method, ...method }));
const SAYS: Record<Method, string> = {
  linux: "A kernel and an initrd, fetched and started.",
  wimboot: "Windows PE, fetched and started.",
  iso: "Read over the network, like a disc in a drive.",
  ipxe: "A script of its own.",
};
</script>

<template>
  <MakeWindow
    class="nb-make-wide"
    :title="of ? `Make a copy of ${of.name}` : 'Add a boot entry'"
    :name="draft.name || 'A new boot entry'"
    :says="of ? `With everything that ${of.name} has.` : SAYS[draft.method]"
    act="Add boot entry"
    :busy="busy"
    :error="elsewhere"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><SystemPicture :system="draft.icon" size="xl" /></template>
    <div class="nb-form grid">
      <BaseField
        v-model="draft.name"
        class="g-col-12 g-col-sm-8"
        label="Name"
        autocapitalize="words"
        autofocus
        :wrong="fields.name"
      />
      <SelectField
        v-model="draft.arch"
        class="g-col-12 g-col-sm-4"
        label="Architecture"
        :options="arches"
        :wrong="fields.arch"
      />
    </div>
    <CardChoice v-model="draft.method" label="How it boots" :cards="cards" long :wrong="fields.method" />
    <LoadFields v-model="draft" :wrong="fields" />
    <IconChoice v-model="draft.icon" />
  </MakeWindow>
</template>

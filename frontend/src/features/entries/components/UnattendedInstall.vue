<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, watch, type WritableComputedRef } from "vue";

import AnswerField from "@/components/AnswerField.vue";
import BaseField from "@/components/BaseField.vue";
import BaseTile from "@/components/BaseTile.vue";
import DiskField from "@/components/DiskField.vue";
import EditionField from "@/components/EditionField.vue";
import NamesAndValues from "@/components/NamesAndValues.vue";
import { useLoad } from "@/composables/useLoad";
import { getAnswerFiles, getEditions, type EntryInFull } from "@/features/entries/api";
import type { EntryDraft } from "@/features/entries/draft";
import { answersOf } from "@/utils/answers";
import { diskNames, WINDOWS_NAMES, withValue, wrongWith } from "@/utils/values";

// The answer file, and what it is told. An image or a script is rarely an installer, so these are only asked for a disk once
// there is an answer file. But a script is filled in with variables itself.
const props = defineProps<{ entry: EntryInFull; wrong: Readonly<Record<string, string>> }>();
const draft = defineModel<EntryDraft>({ required: true });

const files = useLoad(getAnswerFiles);
onMounted(files.load);
// What its installer reads goes by what is saved, and so does whether that is wrong.
const its = computed(() => {
  if (props.entry.template?.id === draft.value.template_id) return answersOf(props.entry);
  const file = files.data.value?.find(({ id }) => id === draft.value.template_id);
  return file && { ...file, wrong: "" };
});

const windows = computed(() => draft.value.method === "wimboot");
const saved = computed(() => Object.keys(props.entry.variables)); // which are never out of sight
const installs = computed(
  () =>
    windows.value ||
    draft.value.method === "linux" ||
    draft.value.template_id > 0 ||
    saved.value.some((name) => diskNames().includes(name)),
);
const tells = computed(() => installs.value || draft.value.method === "ipxe" || saved.value.length > 0);

// ---- the variables that have a field of their own

const variable = (name: string): WritableComputedRef<string> =>
  computed({
    get: () => draft.value.variables[name] ?? "",
    set: (value) => (draft.value.variables = withValue(draft.value.variables, name, value)),
  });
const edition = variable("windows_image");
const editions = useLoad(() => getEditions(props.entry.id));
watch([windows, () => props.entry.files["boot.wim"]], ([is]) => is && void editions.load(), { immediate: true });
const key = variable("windows_product_key");
const password = variable("windows_admin_password");
const elsewhere = computed(() => [...(windows.value ? WINDOWS_NAMES : []), ...diskNames(windows.value)]);
</script>

<template>
  <BaseTile title="Unattended install">
    <div class="nb-form">
      <AnswerField
        v-model="draft.template_id"
        :files="files"
        :saved="entry.template"
        none="None: it stops and asks"
        :its="its"
        :entry="{ name: draft.name, icon: draft.icon, reads: entry.reads ?? '' }"
        :help="its ? 'It answers what the installer would ask.' : ''"
        :wrong="wrong.template_id"
      />
      <template v-if="windows">
        <EditionField v-model="edition" :of="editions" :wrong="wrongWith('windows_image', wrong.variables)" />
        <BaseField
          v-model="key"
          label="Product key"
          mono
          placeholder="XXXXX-XXXXX-XXXXX-XXXXX-XXXXX"
          help="A key fits only its own edition. Without one, Windows installs all the same, and is activated later."
          :wrong="wrongWith('windows_product_key', wrong.variables)"
        />
        <BaseField
          v-model="password"
          label="Administrator password"
          type="password"
          autocomplete="new-password"
          help="It goes into the answer file as it is. Without one, Windows stops the first time it starts and asks."
          :wrong="wrongWith('windows_admin_password', wrong.variables)"
        />
      </template>
      <DiskField v-if="installs" v-model="draft.variables" :windows="windows" :wrong="wrong.variables" />
      <NamesAndValues
        v-if="tells"
        v-model="draft.variables"
        label="Variables"
        :without="installs ? elsewhere : []"
        help="Groups and machines can change these one at a time."
        :wrong="wrong.variables"
      />
    </div>
  </BaseTile>
</template>

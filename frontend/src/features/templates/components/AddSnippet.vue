<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref } from "vue";
import { useRouter } from "vue-router";

import BaseField from "@/components/BaseField.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import SelectField from "@/components/SelectField.vue";
import { useAction } from "@/composables/useAction";
import type { SnippetFormat } from "@/content/formats";
import { addFile } from "@/features/templates/api";
import FilePicture from "@/features/templates/components/FilePicture.vue";
import { formatsOf } from "@/features/templates/words";
import { useToastsStore } from "@/stores/toasts";
import { pageOf } from "@/utils/pages";

const emit = defineEmits<{ close: [] }>();

const router = useRouter();
const toasts = useToastsStore();

const name = ref("");
const format = ref<SnippetFormat>("any");

const { run, busy, error, fields } = useAction(async () => {
  const snippet = await addFile("snippet", { name: name.value, format: format.value });
  toasts.done(`${snippet.name} is added.`, "It is empty, for you to write.");
  await router.push(pageOf("snippet", snippet));
});
</script>

<template>
  <MakeWindow
    title="Add a snippet"
    :name="name || 'A new snippet'"
    says="An empty piece, for what several files are to have in them."
    act="Add snippet"
    :busy="busy"
    :error="Object.keys(fields).length ? undefined : error"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><FilePicture kind="snippet" size="xl" /></template>
    <BaseField v-model="name" label="Name" help="Files include it by this name." autofocus :wrong="fields.name" />
    <SelectField
      v-model="format"
      label="Format"
      :options="formatsOf('snippet')"
      help="It is offered to files of this format."
      :wrong="fields.format"
    />
  </MakeWindow>
</template>

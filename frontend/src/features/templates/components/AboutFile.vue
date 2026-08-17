<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import SelectField from "@/components/SelectField.vue";
import { formatName, FORMATS, pictureOf } from "@/content/formats";
import type { FileInFull, Kind } from "@/features/templates/api";
import FilePicture from "@/features/templates/components/FilePicture.vue";
import type { Written } from "@/features/templates/composables/useWriting";
import { formatsOf } from "@/features/templates/words";

// What a file is called, what it is written in, and a word about it. That is saved together with its text, once somebody
// says so on the page.
const props = defineProps<{ kind: Kind; file: FileInFull; wrong: Readonly<Record<string, string>> }>();
const written = defineModel<Written>({ required: true });
const emit = defineEmits<{ close: [] }>();

const name = ref(written.value.name);
const format = ref(written.value.format);
const comment = ref(written.value.comment);

const says = computed(() => {
  if (props.kind === "snippet") return "A piece that several files can include, so that it is written once.";
  if (format.value === "any" || format.value === "other") return "Read by whatever asks for it.";
  return `${formatName(format.value)}, read by ${FORMATS[format.value].reader}.`;
});
// What a file installs says nothing any more about one that somebody else reads.
const system = computed(() => {
  if (format.value === "any") return "";
  return pictureOf(format.value, format.value === props.file.format && "system" in props.file ? props.file.system : "");
});

function done(): void {
  written.value = { ...written.value, name: name.value, format: format.value, comment: comment.value };
  emit("close");
}
</script>

<template>
  <MakeWindow
    :title="`About this ${kind}`"
    :name="name || `A ${kind} without a name`"
    :says="says"
    act="Done"
    @act="done"
    @close="emit('close')"
  >
    <template #picture><FilePicture :kind="kind" :system="system" size="xl" /></template>
    <BaseField v-model="name" label="Name" autofocus :wrong="wrong.name" />
    <SelectField v-model="format" label="Format" :options="formatsOf(kind)" :wrong="wrong.format" />
    <BaseField
      v-model="comment"
      label="Comment"
      placeholder="What it does"
      autocapitalize="sentences"
      :wrong="wrong.comment"
    />
    <BaseNote icon="info-circle">
      The file is Jinja. Everything about the machine can be used in it: <code>hostname</code>, <code>disk</code>,
      <code>interfaces</code>, and every variable it has.
    </BaseNote>
  </MakeWindow>
</template>

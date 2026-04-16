<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import { useAction } from "@/composables/useAction";
import { deleteFile, type FileInFull, type Kind } from "@/features/templates/api";
import FilePicture from "@/features/templates/components/FilePicture.vue";
import { useToastsStore } from "@/stores/toasts";

const props = defineProps<{ kind: Kind; file: FileInFull; system?: string }>();
const emit = defineEmits<{ close: []; deleted: [] }>();

const toasts = useToastsStore();

const { run, busy, error } = useAction(async () => {
  await deleteFile(props.kind, props.file.id);
  toasts.done(`${props.file.name} is deleted.`);
  emit("deleted");
});

const will = computed((): Change[] => {
  if (!props.file.starter) return [{ icon: "trash3", what: "The file goes", more: "This can’t be undone.", bad: true }];
  const back = {
    icon: "arrow-counterclockwise",
    what: "It can come back as it came",
    more: "It is in the starter files.",
  };
  return props.file.as_it_came
    ? [{ icon: "trash3", what: "The file goes" }, back]
    : [{ icon: "trash3", what: "What was changed in it goes", more: "This can’t be undone.", bad: true }, back];
});
</script>

<template>
  <AskWindow
    :title="`Delete ${file.name}?`"
    act="Delete"
    danger
    :busy="busy"
    :error="error"
    :will="will"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><FilePicture :kind="kind" :system="system" /></template>
    {{ kind === "template" ? "No boot entry uses it" : "Nothing includes it" }}, so no machine notices.
  </AskWindow>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AskWindow from "@/components/AskWindow.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useAction } from "@/composables/useAction";
import { deleteEntry, type EntryInFull } from "@/features/entries/api";
import { useToastsStore } from "@/stores/toasts";

const props = defineProps<{ entry: EntryInFull }>();
const emit = defineEmits<{ close: []; deleted: [] }>();

const toasts = useToastsStore();

const { run, busy, error } = useAction(async () => {
  await deleteEntry(props.entry.id);
  toasts.done(`${props.entry.name} is deleted.`);
  emit("deleted");
});
</script>

<template>
  <AskWindow
    :title="`Delete ${entry.name}?`"
    act="Delete"
    danger
    :busy="busy"
    :error="error"
    :will="[
      {
        icon: 'trash3',
        what: entry.script ? 'The entry and its script go' : 'The entry goes',
        more: 'This can’t be undone.',
        bad: true,
      },
      { icon: 'hdd', what: 'The files on this server stay', more: 'What it loads is not deleted with it.' },
    ]"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><SystemPicture :system="entry.icon" size="lg" /></template>
    Nobody boots it, so no machine notices.
  </AskWindow>
</template>

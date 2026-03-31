<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import { useAction } from "@/composables/useAction";
import { deleteGroup, type GroupInFull } from "@/features/groups/api";
import { useToastsStore } from "@/stores/toasts";

const props = defineProps<{ group: GroupInFull }>();
const emit = defineEmits<{ close: []; deleted: [] }>();

const toasts = useToastsStore();

const { run, busy, error } = useAction(async () => {
  await deleteGroup(props.group.id);
  toasts.done(`${props.group.name} is deleted.`);
  emit("deleted");
});

const will = computed((): Change[] => {
  const entry = props.group.boot_entry;
  return [
    { icon: "trash3", what: "The group goes, and what it adds", more: "This can’t be undone.", bad: true },
    ...(entry ? [{ icon: "power", what: `${entry.name} stays`, more: "What it boots is not deleted with it." }] : []),
  ];
});
</script>

<template>
  <AskWindow
    :title="`Delete ${group.name}?`"
    act="Delete"
    danger
    :busy="busy"
    :error="error"
    :will="will"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><FolderPicture :machines="group.machines" /></template>
    No machine is in it, so none notices.
  </AskWindow>
</template>

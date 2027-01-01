<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import CannotDelete from "@/components/CannotDelete.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { deleteGroup, type GroupInFull } from "@/features/groups/api";
import { getFleet } from "@/features/machines/api";
import MoveWindow from "@/features/machines/components/MoveWindow.vue";
import { useToastsStore } from "@/stores/toasts";
import { count } from "@/utils/words";

// Deletes a group that no machine is in. Until then it says which are, and moves them.
const props = defineProps<{ group: GroupInFull }>();
const emit = defineEmits<{ close: []; changed: []; deleted: [] }>();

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

// ---- its machines, which have to go first

const them = computed(() =>
  props.group.machines.length === 1
    ? { are: "One machine is", move: "Move it", take: "take it" }
    : { are: `${count(props.group.machines.length, "machine")} are`, move: "Move them", take: "take them" },
);

const fleet = useLoad(getFleet);
const theirs = computed(() => fleet.data.value?.items.filter(({ group_id }) => group_id === props.group.id));
async function move(): Promise<void> {
  await fleet.load();
  if (fleet.error.value) toasts.failed("That did not work.", fleet.error.value);
  else if (!theirs.value?.length) emit("changed"); // somebody else has moved them
}
</script>

<template>
  <MoveWindow
    v-if="fleet.data.value && theirs?.length"
    :machines="theirs"
    :fleet="fleet.data.value"
    @changed="emit('changed')"
    @close="emit('close')"
  />
  <CannotDelete
    v-else-if="group.machines.length"
    :title="`${group.name} can’t be deleted yet`"
    :lead="`${them.are} still in it. ${them.move} to another group, or ${them.take} out.`"
    :machines="group.machines"
    @close="emit('close')"
  >
    <template #foot>
      <button type="button" class="btn btn-primary" @click="move">{{ them.move }}…</button>
    </template>
  </CannotDelete>
  <AskWindow
    v-else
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

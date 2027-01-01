<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AskWindow from "@/components/AskWindow.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import { useAction } from "@/composables/useAction";
import { SOURCES } from "@/content/sources";
import { deleteUser, type User } from "@/features/users/api";
import { useToastsStore } from "@/stores/toasts";

const props = defineProps<{ user: User }>();
const emit = defineEmits<{ close: []; deleted: [] }>();

const toasts = useToastsStore();

const { run, busy, error } = useAction(async () => {
  await deleteUser(props.user.id);
  toasts.done(`${props.user.username} is deleted.`);
  emit("deleted");
});
</script>

<template>
  <AskWindow
    :title="`Delete ${user.username}?`"
    act="Delete"
    danger
    :busy="busy"
    :error="error"
    :will="[
      { icon: 'trash3', what: 'The account goes', more: 'With its sessions and its API tokens.', bad: true },
      { icon: 'clock-history', what: 'What they did stays', more: 'Their name stays in the history.' },
      { icon: 'hdd-stack', what: 'No machine changes', more: 'Nothing belongs to one person here.' },
    ]"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><PersonPicture :role="user.role" :off="user.disabled" size="lg" /></template>
    <template v-if="user.source === 'local'">
      The account goes, and can’t be brought back. To keep somebody out for a while, stop them signing in instead.
    </template>
    <template v-else>
      The account goes. If {{ SOURCES[user.source] }} still lets them in, they are added again the next time they sign
      in.
    </template>
  </AskWindow>
</template>

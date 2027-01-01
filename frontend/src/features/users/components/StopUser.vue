<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AskWindow from "@/components/AskWindow.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import { useAction } from "@/composables/useAction";
import { changeUser, type User } from "@/features/users/api";
import { useToastsStore } from "@/stores/toasts";

const props = defineProps<{ user: User }>();
const emit = defineEmits<{ close: []; stopped: [] }>();

const toasts = useToastsStore();

const { run, busy, error } = useAction(async () => {
  await changeUser(props.user.id, { disabled: true });
  toasts.done(`${props.user.username} can’t sign in any more.`);
  emit("stopped");
  emit("close");
});
</script>

<template>
  <AskWindow
    :title="`Stop ${user.username} signing in?`"
    act="Stop them"
    danger
    :busy="busy"
    :error="error"
    :will="[
      { icon: 'box-arrow-right', what: 'They are signed out', more: 'At once, everywhere.' },
      { icon: 'key', what: 'Their API tokens stop working', more: 'Anything that uses one stops with it.', bad: true },
      { icon: 'clock-history', what: 'What they did stays', more: 'Their name stays in the history.' },
    ]"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><PersonPicture :role="user.role" size="lg" /></template>
    Nothing of theirs is lost, and you can let them in again.
  </AskWindow>
</template>

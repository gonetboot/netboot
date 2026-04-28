<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AskWindow from "@/components/AskWindow.vue";
import { useAction } from "@/composables/useAction";
import { makeKey, type Way } from "@/features/ways/api";
import WayPicture from "@/features/ways/components/WayPicture.vue";
import { useToastsStore } from "@/stores/toasts";

// Asks before this server signs with another key: a provider that checks what it signs lets nobody in until it knows that.
const props = defineProps<{ way: Way; address: string; replaces: string }>();
const emit = defineEmits<{ close: []; made: [] }>();

const toasts = useToastsStore();

const { run, busy, error } = useAction(async () => {
  await makeKey(props.address, props.replaces);
  toasts.done("The new certificate is on the page, ready to copy.");
  emit("made");
  emit("close");
});
</script>

<template>
  <AskWindow
    title="Make a new key?"
    act="Make a new one"
    danger
    :busy="busy"
    :error="error"
    :will="[
      { icon: 'key', what: 'This server signs with a new key', more: 'The old one is gone for good.' },
      {
        icon: 'exclamation-lg',
        what: 'Your provider may refuse people',
        more: 'Until it has the new certificate, if it checks what this server signs.',
      },
      { icon: 'check-lg', what: 'The accounts kept here still work', more: 'You can’t lock yourself out.' },
    ]"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><WayPicture :way="way" lit size="lg" /></template>
    Only if the old one got into the wrong hands, or your provider asks for it.
  </AskWindow>
</template>

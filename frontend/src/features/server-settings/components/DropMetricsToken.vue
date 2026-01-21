<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AskWindow from "@/components/AskWindow.vue";
import BasePicture from "@/components/BasePicture.vue";
import { useAction } from "@/composables/useAction";
import { dropMetricsToken } from "@/features/server-settings/api";
import { useToastsStore } from "@/stores/toasts";

const emit = defineEmits<{ close: []; dropped: [] }>();

const toasts = useToastsStore();
const { run, busy, error } = useAction(async () => {
  await dropMetricsToken();
  toasts.done("The metrics can be read without a token.");
  emit("dropped");
  emit("close");
});
</script>

<template>
  <AskWindow
    title="Do without a token?"
    act="Do without it"
    :busy="busy"
    :error="error"
    :will="[
      {
        icon: 'eye',
        what: 'Anybody who reaches this server can read them',
        more: 'They say how many machines there are, and what they asked for.',
        bad: true,
      },
      { icon: 'check-lg', what: 'Whatever sends the token goes on reading', more: 'Nobody looks at it any more.' },
    ]"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><BasePicture icon="speedometer2" colour="slate" size="lg" /></template>
    The token there is stops counting. You can ask for one again.
  </AskWindow>
</template>

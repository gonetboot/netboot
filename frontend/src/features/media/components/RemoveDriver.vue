<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AskWindow from "@/components/AskWindow.vue";
import BasePicture from "@/components/BasePicture.vue";
import { useAction } from "@/composables/useAction";
import { removeDriver, type Driver } from "@/features/media/api";
import { KINDS } from "@/features/media/drivers";
import { useToastsStore } from "@/stores/toasts";
import { amount } from "@/utils/bytes";

// Asks before a driver is removed, because a machine may be in need of it the next time that it is installed.
const props = defineProps<{ driver: Driver }>();
const emit = defineEmits<{ close: []; removed: [] }>();

const toasts = useToastsStore();

const { run, busy, error } = useAction(async () => {
  await removeDriver(props.driver.id);
  toasts.done(`${props.driver.name} is removed.`);
  emit("removed");
  emit("close");
});
</script>

<template>
  <AskWindow
    :title="`Remove ${driver.name}?`"
    act="Remove"
    danger
    :will="[
      { icon: 'trash3', what: 'Its files go', more: `${amount(driver.bytes)} on this server.`, bad: true },
      { icon: 'windows', what: 'Windows is installed without it', more: 'What is installed already keeps it.' },
    ]"
    :busy="busy"
    :error="error"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><BasePicture :icon="KINDS[driver.kind].icon" size="lg" /></template>
    A machine that needs it for its disk or its network can’t be installed with Windows then.
  </AskWindow>
</template>

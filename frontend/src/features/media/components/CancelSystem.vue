<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useAction } from "@/composables/useAction";
import { cancelSystem, type System } from "@/features/media/api";
import { here, percentOf, toFinish } from "@/features/media/words";
import { useToastsStore } from "@/stores/toasts";
import { useUploadsStore } from "@/stores/uploads";
import { amount, amountOf } from "@/utils/bytes";
import { count } from "@/utils/words";

// Asks before a system that is on its way is stopped. It goes on coming meanwhile.
const props = defineProps<{ system: System }>();
const emit = defineEmits<{ close: []; stopped: [] }>();

const toasts = useToastsStore();
const uploads = useUploadsStore();

const { run, busy, error } = useAction(async () => {
  const { id, name } = props.system;
  uploads.stop(id); // or this tab would say that sending it went wrong
  await cancelSystem(id);
  toasts.done(`Getting ${name} is stopped.`);
  emit("stopped");
  emit("close");
});

const says = computed(() => {
  const { came, all, unpacking, waiting_for } = props.system;
  if (waiting_for.length) return `All of it came, and it waits for ${toFinish(waiting_for)}.`;
  if (unpacking) return "All of it came, and it is being unpacked.";
  if (!came) return "Nothing of it is here yet.";
  return all ? `${amountOf(came, all).replace(" of ", " of its ")} are here.` : `${amount(came)} of it are here.`;
});
const machines = computed((): Change => {
  const waiting = props.system.machine_count;
  if (here(props.system))
    return { icon: "hdd-stack", what: "The one that is here stays", more: "Machines go on booting it." };
  return waiting
    ? {
        icon: "hdd-stack",
        what: `${count(waiting, "machine waits", "machines wait")} for it`,
        more: "It can’t boot there until it is here.",
      }
    : { icon: "hdd-stack", what: "No machine changes", more: "Nobody boots it yet." };
});
const will = computed((): Change[] => [
  { icon: "trash3", what: "What came so far goes", more: "Getting it later starts from nothing." },
  machines.value,
]);
</script>

<template>
  <AskWindow
    :title="`Stop getting ${system.name}?`"
    act="Stop it"
    danger
    :will="will"
    :busy="busy"
    :error="error"
    @act="run"
    @close="$emit('close')"
  >
    <template #picture>
      <SystemPicture :system="system.icon" size="lg" :percent="percentOf(system) ?? 0" />
    </template>
    {{ says }}
  </AskWindow>
</template>

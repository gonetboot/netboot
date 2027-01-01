<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import BasePicture from "@/components/BasePicture.vue";
import { useAction } from "@/composables/useAction";
import { deleteNetwork, onIt, type NetworkInFull } from "@/features/networks/api";
import { useToastsStore } from "@/stores/toasts";
import { count } from "@/utils/words";

const props = defineProps<{ network: NetworkInFull }>();
const emit = defineEmits<{ close: []; deleted: [] }>();

const toasts = useToastsStore();

const { run, busy, error } = useAction(async () => {
  await deleteNetwork(props.network.id);
  toasts.done(`${props.network.name} is deleted.`);
  emit("deleted");
});

// Whoever DHCP gave an address goes on with it until they would have to ask for it again.
const leases = computed(() => {
  const { machines, others } = onIt(props.network);
  return machines + others;
});
const will = computed((): Change[] => [
  {
    icon: "trash3",
    what: "Its settings go",
    more: "Its gateway, name servers and domain. This can’t be undone.",
    bad: true,
  },
  ...(leases.value
    ? [
        {
          icon: "clock-history",
          what: `${count(leases.value, "address", "addresses")} given out ${leases.value === 1 ? "is" : "are"} forgotten`,
          more: "Whoever has one keeps it until its lease ends, and gets none from here again.",
          bad: true,
        },
      ]
    : []),
  {
    icon: "hdd-stack",
    what: "No machine changes",
    more: `None ${leases.value ? "is set to have" : "has"} an address in ${props.network.subnet}.`,
  },
]);
</script>

<template>
  <AskWindow
    :title="`Delete ${network.name}?`"
    act="Delete"
    danger
    :busy="busy"
    :error="error"
    :will="will"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><BasePicture icon="diagram-3" colour="teal" size="lg" /></template>
    {{
      leases
        ? "None of your machines is set to be on it, but DHCP has given out addresses there."
        : "Nobody is on it, so nothing that runs notices."
    }}
  </AskWindow>
</template>

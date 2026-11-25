<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import { useAction } from "@/composables/useAction";
import { deleteMachines, type Listed } from "@/features/machines/api";
import MachinePictures from "@/features/machines/components/MachinePictures.vue";
import { spokenOf } from "@/features/machines/words";
import { useToastsStore } from "@/stores/toasts";
import { isInstalling } from "@/utils/machines";
import { some } from "@/utils/words";

// Asks before machines are forgotten. Of one it can say on which network its address is.
const props = defineProps<{ machines: Listed[]; network?: string }>();
const emit = defineEmits<{ close: []; changed: []; deleted: [] }>(); // changed: one of them may be gone, and none is deleted

const toasts = useToastsStore();

const them = computed(() => spokenOf(props.machines));
const will = computed((): Change[] => {
  const { one } = them.value;
  const addresses = props.machines.map(({ address }) => address).filter(Boolean);
  const busy = props.machines.filter(isInstalling);
  return [
    {
      icon: "trash3",
      what: one ? "Its settings and its history go" : "Their settings and their history go",
      more: "This can’t be undone.",
      bad: true,
    },
    ...(addresses.length
      ? [
          {
            icon: "geo-alt",
            what: addresses.length === 1 ? "Its address is free again" : "Their addresses are free again",
            more: `${some(addresses)}${props.network ? `, on ${props.network}` : ""}.`,
          },
        ]
      : []),
    busy.length
      ? {
          icon: "arrow-down-short",
          what: `${some(busy.map(({ name }) => name))} ${busy.length === 1 ? "is" : "are"} installing now`,
          more: "That goes on by itself, and nobody hears how it ends.",
        }
      : {
          icon: "hdd",
          what: one ? "It keeps running" : "They keep running",
          more: one ? "It boots from its own disk." : "They boot from their own disks.",
        },
    {
      icon: "plus-lg",
      what: one ? "If it asks to boot again" : "If they ask to boot again",
      more: one
        ? "It is listed under Asked to boot, as a machine nobody has added."
        : "They are listed under Asked to boot, as machines nobody has added.",
    },
  ];
});

const { run, busy, error } = useAction(async () => {
  await deleteMachines(props.machines.map(({ id }) => id));
  toasts.done(`${them.value.name} ${them.value.one ? "is" : "are"} deleted.`);
});
async function act(): Promise<void> {
  if (await run()) emit("deleted");
  else emit("changed");
}
</script>

<template>
  <AskWindow
    :title="`Delete ${them.name}?`"
    act="Delete"
    danger
    :busy="busy"
    :error="error"
    :will="will"
    @act="act"
    @close="emit('close')"
  >
    <template #picture><MachinePictures :machines="machines" /></template>
    {{
      them.one
        ? "Netboot forgets it. The machine itself is not touched."
        : `Netboot forgets ${them.names}. The machines themselves are not touched.`
    }}
  </AskWindow>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useAction } from "@/composables/useAction";
import { removeSystem, type Source, type SystemInFull } from "@/features/media/api";
import { hostOf } from "@/features/media/words";
import { useToastsStore } from "@/stores/toasts";
import { amount } from "@/utils/bytes";
import { listed } from "@/utils/words";

// Asks before a system is removed that nobody boots.
const props = defineProps<{ system: SystemInFull; mirrored: boolean }>(); // mirrored: a mirror has it
const emit = defineEmits<{ close: []; removed: [] }>();

const toasts = useToastsStore();

const { run, busy, error } = useAction(async () => {
  await removeSystem(props.system.id);
  toasts.done(`${props.system.name} is removed.`);
  emit("removed");
  emit("close");
});

const back = computed((): Change => {
  const { source, from, by } = props.system;
  const again = { icon: "arrow-repeat", what: "To have it back, get it again" };
  const ways: Record<Source, Change> = {
    mirror: { ...again, more: `It is fetched from ${hostOf(from)}.` },
    address: { ...again, more: `It came from ${hostOf(from)}.` },
    upload: {
      icon: "cloud-upload",
      what: "To have it back, upload it again",
      more: `It was an image from ${by}${props.mirrored ? "." : ", and no mirror has it."}`,
    },
    server: { icon: "disc", what: "The image that it came from stays", more: `It is ${from}, on this server.` },
  };
  return ways[source];
});
const will = computed((): Change[] => {
  const entries = props.system.boot_entries.map(({ name }) => name);
  return [
    { icon: "trash3", what: "Its files go", more: `${amount(props.system.bytes)} on this server.`, bad: true },
    ...(entries.length === 1
      ? [{ icon: "power", what: "Its boot entry goes with it", more: "It can’t be chosen for a machine any more." }]
      : []),
    ...(entries.length > 1
      ? [{ icon: "power", what: "Its boot entries go with it", more: `These are ${listed(entries)}.` }]
      : []),
    back.value,
  ];
});
</script>

<template>
  <AskWindow
    :title="`Remove ${system.name}?`"
    act="Remove"
    danger
    :will="will"
    :busy="busy"
    :error="error"
    @act="run"
    @close="$emit('close')"
  >
    <template #picture><SystemPicture :system="system.icon" size="lg" /></template>
    Nobody boots it, so no machine notices.
  </AskWindow>
</template>

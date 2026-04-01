<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AskWindow from "@/components/AskWindow.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import { useAction } from "@/composables/useAction";
import { installAll, startAll, type Group } from "@/features/groups/api";
import { asItIs, askingOf } from "@/features/groups/asking";
import type { Plan } from "@/features/groups/plan";
import { useToastsStore } from "@/stores/toasts";
import { count } from "@/utils/words";

// Asks before all machines of a group install what they boot, or start it. What will come of that goes by what is saved. So
// it says so when something on the page is not (unsaved).
const props = defineProps<{ group: Group; plan: Plan; unsaved: boolean }>();
const emit = defineEmits<{ close: []; asked: [] }>();

const toasts = useToastsStore();

const asking = computed(() => askingOf(props.group, props.plan));
const UNSAVED = { icon: "pencil", what: "What you changed does not count", more: "It is not saved yet." };

const { run, busy, error } = useAction(async () => {
  const { installs } = props.plan;
  const { asked, not_asked } = await (installs ? installAll : startAll)(props.group.id);
  if (asked) {
    const does = installs ? "install" : "start";
    const more = not_asked.length ? `Restart the others. ${asItIs(not_asked)}.` : "Restart them, and it begins.";
    toasts.done(`${count(asked, `machine ${does}s at its`, `machines ${does} at their`)} next boot.`, more);
  } else {
    toasts.failed("No machine was asked.", "What they are set to has changed in the meantime.");
  }
  emit("asked");
  emit("close");
});
</script>

<template>
  <AskWindow
    :title="asking.title"
    :act="asking.act"
    :danger="plan.installs"
    :busy="busy"
    :error="error"
    :will="unsaved ? [UNSAVED, ...asking.will] : asking.will"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><FolderPicture :machines="group.machines" /></template>
    {{ asking.why }}
  </AskWindow>
</template>

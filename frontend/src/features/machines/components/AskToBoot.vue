<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";

import type { Machine } from "@/api/types";
import AskWindow from "@/components/AskWindow.vue";
import { useAction } from "@/composables/useAction";
import { install, start } from "@/features/machines/api";
import { asItIs, askingOf } from "@/features/machines/asking";
import MachinePictures from "@/features/machines/components/MachinePictures.vue";
import type { Plan } from "@/features/machines/plan";
import { useToastsStore } from "@/stores/toasts";
import { isInstalling } from "@/utils/machines";
import { count } from "@/utils/words";

// Asks before machines install what they boot, or start it: some that somebody has picked, or all that are in a group. What
// will come of that goes by what is saved, so it says so when something on the page is not (unsaved).
const props = defineProps<{ machines: Machine[]; plan: Plan; group?: string; unsaved?: boolean }>();
const emit = defineEmits<{ close: []; asked: [] }>();

const toasts = useToastsStore();

const asking = computed(() => askingOf(props.machines, props.plan, props.group));
// An install can end while somebody is asked whether it is to start over. To install once more is another question, which
// must not take the place of this one under somebody's finger.
const goesOn = computed(() => props.machines.length === 1 && isInstalling(props.machines[0]!));
watch(goesOn, (still) => {
  if (!still) emit("close");
});
const UNSAVED = { icon: "pencil", what: "What you changed does not count", more: "It is not saved yet." };

const { run, busy, error } = useAction(async () => {
  const { installs, asked: meant } = props.plan;
  const { asked, not_asked } = await (installs ? install : start)(meant);
  const others = props.machines.filter((one) => !meant.includes(one) || not_asked.some(({ id }) => id === one.id));
  const does = installs ? "install" : "start";
  if (asked && props.machines.length === 1) {
    toasts.done(`${props.machines[0]!.name} ${does}s at its next boot.`, "Restart it from the network, and it begins.");
  } else if (asked) {
    const more = others.length
      ? `Restart the others from the network. ${asItIs(others)}.`
      : "Restart them from the network, and it begins.";
    toasts.done(`${count(asked, `machine ${does}s at its`, `machines ${does} at their`)} next boot.`, more);
  } else {
    toasts.failed("No machine was asked.", "What they are set to has changed in the meantime.");
  }
});
// When one of them is gone nothing was asked of any, and then too the page has to read what there is.
async function ask(): Promise<void> {
  const done = await run();
  emit("asked");
  if (done) emit("close");
}
</script>

<template>
  <AskWindow
    :title="asking.title"
    :act="asking.act"
    :danger="plan.installs"
    :busy="busy"
    :error="error"
    :will="unsaved ? [UNSAVED, ...asking.will] : asking.will"
    @act="ask"
    @close="emit('close')"
  >
    <template #picture>
      <slot name="picture"><MachinePictures :machines="machines" /></slot>
    </template>
    {{ asking.why }}
  </AskWindow>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { getEntries } from "@/features/entries/api";
import { toOwnDisks, type Fleet, type Listed } from "@/features/machines/api";
import { askingOf, asItIs } from "@/features/machines/asking";
import AskToBoot from "@/features/machines/components/AskToBoot.vue";
import BootsWindow from "@/features/machines/components/BootsWindow.vue";
import DeleteMachines from "@/features/machines/components/DeleteMachines.vue";
import MoveWindow from "@/features/machines/components/MoveWindow.vue";
import { useAskToBoot } from "@/features/machines/composables/useAskToBoot";
import { planOf } from "@/features/machines/plan";
import { keepingDisks } from "@/features/machines/words";
import { useToastsStore } from "@/stores/toasts";

// The bar for the machines that somebody has picked, with what can be done to all of them.
const props = defineProps<{ machines: Listed[]; fleet: Fleet }>();
const emit = defineEmits<{ end: []; changed: [] }>();

const toasts = useToastsStore();

const entries = useLoad(getEntries);
onMounted(entries.load);

const plan = computed(() =>
  planOf(
    props.machines,
    entries.data.value,
    props.fleet.groups.filter(({ paused }) => paused),
  ),
);
const { does, asking } = useAskToBoot(() => plan.value);
const button = computed(() => (does.value ? askingOf(props.machines, plan.value).button : "Install again…"));
function boot(): void {
  if (does.value) {
    void entries.load();
    asking.value = true;
    return;
  }
  const why = plan.value.left.map((some) => `${asItIs(some.machines)}. ${some.why}`).join(" ");
  toasts.failed("Nothing would happen.", why);
}

const open = ref<"entry" | "group" | "delete" | null>(null);

function deleted(): void {
  emit("changed");
  emit("end");
}

// Those that wait for their next boot can be told not to do anything then. That harms nothing, so it is done at once.
const waiting = computed(() => props.machines.length > 0 && props.machines.every(({ state }) => state === "ready"));
const { run, busy, error } = useAction(async () => {
  const { machines } = props;
  await toOwnDisks(machines.map(({ id }) => id));
  toasts.done(...keepingDisks(machines));
});
async function keepOwnDisks(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("That did not work.", error.value);
  emit("changed");
}
</script>

<template>
  <div class="nb-save nb-bar">
    <div role="region" aria-label="What is picked">
      <p role="status">
        {{ machines.length ? `${machines.length.toLocaleString("en-US")} picked` : "Pick some machines" }}
      </p>
      <button v-if="waiting" type="button" class="btn btn-soft" :disabled="busy" @click="keepOwnDisks">
        <i class="bi bi-hdd" aria-hidden="true"></i
        ><span>{{ machines.length > 1 ? "Keep their own disks" : "Keep its own disk" }}</span>
      </button>
      <button v-else type="button" class="btn btn-soft" :disabled="!machines.length" @click="boot">
        <i class="bi bi-arrow-repeat" aria-hidden="true"></i><span>{{ button }}</span>
      </button>
      <button type="button" class="btn btn-soft" :disabled="!machines.length" @click="open = 'entry'">
        <i class="bi bi-power" aria-hidden="true"></i><span>Boots into…</span>
      </button>
      <button type="button" class="btn btn-soft" :disabled="!machines.length" @click="open = 'group'">
        <i class="bi bi-collection" aria-hidden="true"></i><span>Move…</span>
      </button>
      <button type="button" class="btn btn-soft" :disabled="!machines.length" @click="open = 'delete'">
        <i class="bi bi-trash3" aria-hidden="true"></i><span>Delete…</span>
      </button>
      <button
        type="button"
        class="btn btn-primary btn-sm btn-round"
        aria-label="Pick nothing"
        title="Pick nothing"
        @click="emit('end')"
      >
        <i class="bi bi-x-lg" aria-hidden="true"></i>
      </button>
    </div>
  </div>
  <template v-if="machines.length">
    <AskToBoot v-if="asking" :machines="machines" :plan="plan" @close="asking = false" @asked="emit('changed')" />
    <BootsWindow
      v-if="open === 'entry'"
      :machines="machines"
      :fleet="fleet"
      :entries="entries"
      @close="open = null"
      @changed="emit('changed')"
    />
    <MoveWindow
      v-else-if="open === 'group'"
      :machines="machines"
      :fleet="fleet"
      @close="open = null"
      @changed="emit('changed')"
    />
    <DeleteMachines
      v-else-if="open === 'delete'"
      :machines="machines"
      @close="open = null"
      @changed="emit('changed')"
      @deleted="deleted"
    />
  </template>
</template>

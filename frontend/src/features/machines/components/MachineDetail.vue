<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";

import type { MachineEvent } from "@/api/types";
import BaseChip from "@/components/BaseChip.vue";
import BaseMenu from "@/components/BaseMenu.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import MenuItem from "@/components/MenuItem.vue";
import PageHero from "@/components/PageHero.vue";
import SentWindow from "@/components/SentWindow.vue";
import { useNow } from "@/composables/useNow";
import { STATES } from "@/content/states";
import { previewMachine, type MachineInFull } from "@/features/machines/api";
import AskToBoot from "@/features/machines/components/AskToBoot.vue";
import CopyMachine from "@/features/machines/components/CopyMachine.vue";
import DeedButton from "@/features/machines/components/DeedButton.vue";
import DeleteMachines from "@/features/machines/components/DeleteMachines.vue";
import ItsNetwork from "@/features/machines/components/ItsNetwork.vue";
import MachineFacts from "@/features/machines/components/MachineFacts.vue";
import MachineStatus from "@/features/machines/components/MachineStatus.vue";
import NextBoot from "@/features/machines/components/NextBoot.vue";
import WhatHappened from "@/features/machines/components/WhatHappened.vue";
import WhatIsTold from "@/features/machines/components/WhatIsTold.vue";
import WhatItBoots from "@/features/machines/components/WhatItBoots.vue";
import { useStill } from "@/features/machines/composables/useStill";
import { planOf } from "@/features/machines/plan";
import { inShort, storyIn } from "@/features/machines/words";
import type { NetworkInFull } from "@/features/networks/api";
import { useSessionStore } from "@/stores/session";

const props = defineProps<{
  of: { machine: MachineInFull; happened: MachineEvent[]; network: NetworkInFull | null };
}>();
const emit = defineEmits<{ changed: [] }>();

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const may = computed(() => session.can("operator"));
const now = useNow();

const { shown, atOnce } = useStill(
  () => props.of,
  ({ machine }) => [machine.state, machine.boot_entry?.id, machine.group?.paused].join(),
);
const machine = computed(() => shown.value.machine);
const state = computed(() => machine.value.state);

// What was pressed can go with how the machine was doing, and then the keyboard goes on from the page.
let pressed = false;
function changed(): void {
  pressed = true;
  atOnce();
  emit("changed");
}
watch(
  shown,
  () => {
    if (pressed && document.activeElement === document.body)
      document.getElementById("main")?.focus({ preventScroll: true });
    pressed = false;
  },
  { flush: "post" },
);

const story = computed(() => storyIn(machine.value, machine.value.group, now.value));
const primary = computed(() => machine.value.interfaces.find((card) => card.primary));

const hasStatus = computed(() => !["ready", "own_disk"].includes(state.value));
const hasNext = computed(() => ["ready", "own_disk", "installed", "stopped", "silent"].includes(state.value));

// ---- having it install, or start what it boots. That it is asked about is in the address, for others to lead there.

const plan = computed(() => {
  const { boot_entry, group } = machine.value;
  return planOf([machine.value], boot_entry ? [boot_entry] : [], group?.paused ? [group] : []);
});
const why = computed(() => plan.value.left[0]?.why); // nothing would come of it
const asking = computed(() => may.value && "again" in route.query);
const ask = (): void => void router.push({ query: { again: null } });
const close = (): void => void (asking.value && router.replace({ query: {} }));
// What was asked about one of the two, or about one system, must never become another under somebody's finger.
watch(() => [plan.value.installs, machine.value.boot_entry_id].join(), close);

const open = ref<"copy" | "sent" | "delete" | null>(null);
</script>

<template>
  <PageHero :title="machine.name">
    <template #picture><MachinePicture :machine="machine" size="xl" /></template>
    <template #chip>
      <BaseChip :tone="STATES[state].tone" :icon="STATES[state].icon">{{ STATES[state].word }}</BaseChip>
    </template>
    {{ inShort(machine, machine.group, now) }}
    <template v-if="may" #acts>
      <DeedButton v-if="state === 'installed' && story.deed" :machine="machine" :deed="story.deed" @changed="changed" />
      <RouterLink
        class="btn"
        :class="state === 'own_disk' ? 'btn-primary' : 'btn-tile'"
        :to="{ name: 'machine-edit', params: { id: machine.id } }"
        >Edit</RouterLink
      >
      <BaseMenu>
        <MenuItem icon="copy" @click="open = 'copy'">Make a copy…</MenuItem>
        <MenuItem icon="eye" @click="open = 'sent'">See what it is sent</MenuItem>
        <hr class="dropdown-divider" />
        <MenuItem icon="trash3" bad @click="open = 'delete'">Delete…</MenuItem>
      </BaseMenu>
    </template>
  </PageHero>
  <div class="grid nb-stacks">
    <div class="nb-stack g-col-12 g-col-lg-7">
      <MachineStatus v-if="hasStatus" :machine="machine" :now="now" @changed="changed" />
      <ItsNetwork v-else :machine="machine" :network="shown.network" />
    </div>
    <div class="nb-stack g-col-12 g-col-lg-5">
      <NextBoot v-if="hasNext" :machine="machine" :why="why" :asking="asking" @ask="ask" @changed="changed" />
      <WhatItBoots :machine="machine" @sent="open = 'sent'" />
      <MachineFacts :machine="machine" />
    </div>
    <div class="nb-stack g-col-12 g-col-lg-7">
      <ItsNetwork v-if="hasStatus" :machine="machine" :network="shown.network" />
      <WhatHappened :events="shown.happened" :now="now" />
    </div>
  </div>
  <WhatIsTold v-if="machine.boot_entry?.template && machine.told.length" :told="machine.told" />

  <BaseWindow v-if="asking && why" title="Nothing would happen" :lead="why" @close="close">
    <template #foot><button type="button" class="btn btn-primary" @click="close">Close</button></template>
  </BaseWindow>
  <AskToBoot v-else-if="asking" :machines="[machine]" :plan="plan" @close="close" @asked="changed" />
  <CopyMachine v-if="open === 'copy'" :machine="machine" @close="open = null" />
  <SentWindow
    v-else-if="open === 'sent'"
    :title="`What ${machine.name} is sent`"
    :read="() => previewMachine(machine.id)"
    @close="open = null"
  />
  <DeleteMachines
    v-else-if="open === 'delete'"
    :machines="[machine]"
    :network="primary?.network?.name"
    @close="open = null"
    @changed="changed"
    @deleted="router.push({ name: 'machines' })"
  />
</template>

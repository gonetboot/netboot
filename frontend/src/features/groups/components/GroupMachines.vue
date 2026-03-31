<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from "vue";

import type { Machine } from "@/api/types";
import BaseApp from "@/components/BaseApp.vue";
import BaseTile from "@/components/BaseTile.vue";
import MachineApp from "@/components/MachineApp.vue";
import { useSessionStore } from "@/stores/session";

// The machines of a group, as each is doing. Of very many it shows the first at first, so that the page stays quick, and the
// rest once somebody wants them.
const props = defineProps<{ machines: Machine[]; paused: boolean }>();

const session = useSessionStore();

// With network boot off each starts from its own disk, and that is said of those that would need no word otherwise.
const asTheyStart = computed(() =>
  props.machines.map((one): Machine =>
    props.paused && one.state === "installed" ? { ...one, state: "own_disk" } : one,
  ),
);

const MANY = 60;
const AT_FIRST = 24;
const all = ref(false);
const shown = computed(() =>
  asTheyStart.value.slice(0, all.value || props.machines.length <= MANY ? undefined : AT_FIRST),
);
const hidden = computed(() => props.machines.length - shown.value.length);

// The button goes with that, so the keyboard goes on to the first that came in its place.
const list = useTemplateRef<HTMLElement>("list");
async function showAll(): Promise<void> {
  all.value = true;
  await nextTick();
  (list.value?.children[AT_FIRST] as HTMLElement | undefined)?.focus();
}
</script>

<template>
  <BaseTile title="Its machines">
    <div v-if="machines.length" ref="list" class="nb-apps">
      <MachineApp v-for="machine in shown" :key="machine.id" :machine="machine" />
      <BaseApp v-if="hidden" button name="and more" @click="showAll">
        <span class="nb-ico nb-ico-more">+{{ hidden.toLocaleString("en-US") }}</span>
      </BaseApp>
    </div>
    <p v-else class="text-body-secondary">
      Nobody yet.
      <template v-if="session.can('operator')">Choose this group for a machine, and its icon is here.</template>
    </p>
  </BaseTile>
</template>

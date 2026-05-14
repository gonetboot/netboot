<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import BaseTile from "@/components/BaseTile.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import { useNow } from "@/composables/useNow";
import { STATES } from "@/content/states";
import type { GroupOfThem, Listed } from "@/features/machines/api";
import PickMark from "@/features/machines/components/PickMark.vue";
import type { Picks } from "@/features/machines/composables/usePicks";
import { timeLeft } from "@/utils/machines";
import { onDay } from "@/utils/time";

// The same machines in columns. A tablet has room for four of them, and a phone for a name and how that machine is doing.
const props = defineProps<{ machines: Listed[]; groups: GroupOfThem[]; cut: boolean; picks: Picks }>();

const now = useNow();
const nameOf = computed(() => new Map(props.groups.map(({ id, name }) => [id, name])));

const AT_FIRST = 100;
const all = ref(false);
const shown = computed(() => (props.cut && !all.value ? props.machines.slice(0, AT_FIRST) : props.machines));

const list = useTemplateRef<HTMLElement>("list");
async function showAll(): Promise<void> {
  all.value = true;
  await nextTick();
  list.value?.querySelectorAll<HTMLElement>(".stretched-link")[AT_FIRST]?.focus();
}

const picksAll = computed(() => !props.machines.every(({ id }) => props.picks.has(id)));
</script>

<template>
  <BaseTile>
    <div ref="list" class="nb-list" :class="{ 'user-select-none': picks.on.value }" role="table" aria-label="Machines">
      <div class="nb-list-head" role="row">
        <span role="columnheader">
          Machine
          <button v-if="picks.on.value" type="button" class="btn btn-sm btn-soft" @click="picks.pressAll(machines)">
            {{ picksAll ? "Pick all" : "Pick none" }}
          </button>
        </span>
        <span role="columnheader">State</span>
        <span role="columnheader">Boots into</span>
        <span role="columnheader">Address</span>
        <span role="columnheader">Group</span>
        <span role="columnheader">Installed</span>
      </div>
      <div
        v-for="machine in shown"
        :key="machine.id"
        class="nb-list-row"
        :class="{ active: picks.has(machine.id) }"
        role="row"
      >
        <span role="cell">
          <span class="nb-list-picture">
            <MachinePicture :machine="machine" size="sm" />
            <PickMark v-if="picks.on.value" :on="picks.has(machine.id)" />
          </span>
          <span>
            <button
              v-if="picks.on.value"
              type="button"
              class="stretched-link"
              :aria-pressed="picks.has(machine.id)"
              @click="picks.press(machine.id, $event.shiftKey)"
            >
              {{ machine.name }}
            </button>
            <RouterLink v-else class="stretched-link" :to="{ name: 'machine', params: { id: machine.id } }">{{
              machine.name
            }}</RouterLink>
            <small>{{ machine.mac }}</small>
          </span>
        </span>
        <span role="cell">
          <BaseChip :tone="STATES[machine.state].tone" :icon="STATES[machine.state].icon">{{
            STATES[machine.state].word
          }}</BaseChip>
          <small v-if="timeLeft(machine)">{{ timeLeft(machine) }}</small>
        </span>
        <span role="cell" :class="{ 'text-body-secondary': !machine.system }">{{
          machine.system || "Nothing yet"
        }}</span>
        <span role="cell" :class="{ 'text-body-secondary': !machine.address }">{{
          machine.address || "From DHCP"
        }}</span>
        <span role="cell" :class="{ 'text-body-secondary': !machine.group_id }">{{
          nameOf.get(machine.group_id ?? 0) ?? "None"
        }}</span>
        <span role="cell">{{ machine.installed_at ? onDay(new Date(machine.installed_at), now) : "Never" }}</span>
      </div>
    </div>
    <div v-if="shown.length < machines.length" class="nb-acts">
      <button type="button" class="btn btn-sm btn-soft" @click="showAll">
        Show all {{ machines.length.toLocaleString("en-US") }}
      </button>
    </div>
  </BaseTile>
</template>

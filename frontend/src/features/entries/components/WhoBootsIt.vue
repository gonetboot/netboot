<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import MachineApp from "@/components/MachineApp.vue";
import type { EntryInFull } from "@/features/entries/api";
import { useSessionStore } from "@/stores/session";
import { count, listed } from "@/utils/words";

// The machines that boot an entry, as each is doing, and what has them do so: a group, or each by itself.
const props = defineProps<{ entry: EntryInFull }>();

const session = useSessionStore();

const through = computed(() => {
  const { groups, machines } = props.entry;
  const having = groups.filter(({ id }) => machines.some(({ group_id }) => group_id === id));
  const alone = machines.filter(({ group_id }) => !having.some(({ id }) => id === group_id)).length;
  const names = having.length > 3 ? count(having.length, "group") : listed(having.map(({ name }) => name));
  if (!machines.length) return "";
  if (!having.length) return alone === 1 ? "On its own" : "Each on its own";
  if (alone) return `${machines.length - alone} through ${names}, ${alone} on ${alone === 1 ? "its" : "their"} own`;
  return machines.length === 1 ? `Through ${names}` : `All of them through ${names}`;
});

const AT_FIRST = 28;
const all = ref(false);
const shown = computed(() => (all.value ? props.entry.machines : props.entry.machines.slice(0, AT_FIRST)));
</script>

<template>
  <BaseTile title="Who boots it" :note="through">
    <div v-if="entry.machines.length" class="nb-apps">
      <MachineApp v-for="machine in shown" :key="machine.id" :machine="machine" />
    </div>
    <p v-else class="text-body-secondary">
      Nobody yet<template v-if="entry.groups.length"
        >, though it is set for {{ listed(entry.groups.map(({ name }) => name)) }}</template
      >.
      <template v-if="session.can('operator')">Choose it for a machine or a group, and its icon is here.</template>
    </p>
    <div v-if="entry.machines.length > AT_FIRST" class="nb-acts">
      <button type="button" class="btn btn-sm btn-soft" :aria-expanded="all" @click="all = !all">
        {{ all ? "Show fewer" : `Show all ${entry.machines.length.toLocaleString("en-US")}` }}
      </button>
    </div>
  </BaseTile>
</template>

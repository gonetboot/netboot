<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import type { BootEntry } from "@/api/types";
import BaseChip from "@/components/BaseChip.vue";
import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import PageHeader from "@/components/PageHeader.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { METHODS } from "@/content/methods";
import { getEntries } from "@/features/entries/api";
import AddEntry from "@/features/entries/components/AddEntry.vue";
import { boots } from "@/features/entries/words";
import { useSessionStore } from "@/stores/session";
import { lacking } from "@/utils/machines";
import { count } from "@/utils/words";

const session = useSessionStore();
const may = computed(() => session.can("operator"));

const entries = useLoad(getEntries);
onMounted(entries.load);
useKeepUp(entries.load, 10);

function about(entry: BootEntry): string {
  if (entry.lacks.length) return `It ${lacking(entry.lacks)}, so no machine can start it`;
  return [METHODS[entry.method].name, entry.template && `answered by ${entry.template.name}`]
    .filter(Boolean)
    .join(", ");
}

const adding = ref(false);
</script>

<template>
  <PageHeader
    find
    title="Boot entries"
    lead="What a machine can be told to boot: systems to install, and tools to start."
  >
    <button v-if="may" type="button" class="btn btn-primary" @click="adding = true">Add boot entry</button>
  </PageHeader>
  <BaseLoaded v-slot="{ data }" :of="entries" what="the boot entries">
    <BaseTile v-if="data.length">
      <ul class="nb-rows">
        <BaseRow
          v-for="entry in data"
          :key="entry.id"
          :name="entry.name"
          :to="{ name: 'boot-entry', params: { id: entry.id } }"
        >
          <template #picture><SystemPicture :system="entry.icon" /></template>
          <template v-if="entry.lacks.length" #chip>
            <BaseChip tone="warning" icon="exclamation-triangle-fill">Incomplete</BaseChip>
          </template>
          {{ about(entry) }}
          <span
            v-if="entry.machines.length || !entry.lacks.length"
            class="d-block d-sm-none mt-1 text-body-emphasis fw-semibold"
            >{{ boots(entry) }}</span
          >
          <template #end>
            <span class="d-none d-lg-flex gap-1" aria-hidden="true">
              <MachinePicture
                v-for="machine in entry.machines.slice(0, 8)"
                :key="machine.id"
                :machine="machine"
                size="xs"
              />
            </span>
            <span class="d-none d-sm-inline">
              {{ entry.machines.length ? count(entry.machines.length, "machine") : "Nobody" }}
            </span>
          </template>
        </BaseRow>
      </ul>
    </BaseTile>
    <BaseEmptyState v-else icon="power" title="Nothing to boot yet">
      Machines are sent to their own disk until there is something.
      <template v-if="may">Add an entry for each system to install, and for each tool to start.</template>
      <template v-if="may" #acts>
        <button type="button" class="btn btn-primary" @click="adding = true">Add boot entry</button>
      </template>
    </BaseEmptyState>
  </BaseLoaded>
  <AddEntry v-if="adding" @close="adding = false" @added="entries.load" />
</template>

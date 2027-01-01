<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseTile from "@/components/BaseTile.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { STATES, type State } from "@/content/states";
import type { Group } from "@/features/groups/api";
import { about } from "@/features/groups/words";
import { pageOf } from "@/utils/pages";
import { count } from "@/utils/words";

// A group in the list: the folder with its machines, what they boot, and how many of them are doing what.
const props = defineProps<{ group: Group }>();

// What they boot may make nothing of an answer file, a memory test for one, and then none of them gets that of the group.
const boots = computed(() => {
  const { boot_entry, template, machines } = props.group;
  const answers = template && (!machines.length || machines.some((machine) => machine.template?.id === template.id));
  return (boot_entry?.name ?? "Each decides for itself") + (answers ? `, answered by ${template.name}` : "");
});

// Whatever somebody has to look after counts as stopped. Which of it that is stands with the machine.
const COUNTED: { states: [State, ...State[]]; one: string; several?: string }[] = [
  { states: ["stopped", "cannot_boot", "silent"], one: "stopped" },
  { states: ["installing", "booting"], one: "installing" },
  { states: ["ready"], one: "at its next boot", several: "at their next boot" },
  { states: ["installed"], one: "installed" },
];
const chips = computed(() =>
  COUNTED.map(({ states, one, several = one }) => {
    const n = props.group.machines.filter(({ state }) => states.includes(state)).length;
    return { n, words: count(n, one, several), look: STATES[states[0]] };
  }).filter(({ n }) => n > 0),
);
</script>

<template>
  <BaseTile>
    <div class="nb-group">
      <FolderPicture :machines="group.machines" />
      <div>
        <h2>
          <RouterLink class="stretched-link" :to="pageOf('group', group)">
            {{ group.name }}
          </RouterLink>
        </h2>
        <p>{{ about(group) }}</p>
        <p class="nb-boots">
          <SystemPicture v-if="group.boot_entry" :system="group.boot_entry.icon" size="xs" />
          <BasePicture v-else icon="slash-lg" none size="xs" />
          {{ boots }}
        </p>
        <div class="nb-chips">
          <BaseChip v-if="group.paused" tone="warning" icon="pause-fill">Network boot is off</BaseChip>
          <BaseChip v-for="{ words, look } in chips" :key="words" :tone="look.tone" :icon="look.icon">
            {{ words }}
          </BaseChip>
        </div>
      </div>
    </div>
  </BaseTile>
</template>

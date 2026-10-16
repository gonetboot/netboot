<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseRow from "@/components/BaseRow.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import { useNow } from "@/composables/useNow";
import type { Overview } from "@/features/overview/api";
import { others, since } from "@/features/overview/words";
import { useSessionStore } from "@/stores/session";
import { storyOf } from "@/utils/machines";
import { pageOf } from "@/utils/pages";
import { capital, count } from "@/utils/words";

// The machines that somebody has to look after. Of one it says what went wrong, and what can be done. Several are a list.
const props = defineProps<{ overview: Overview }>();

const AT_MOST = 3;
const session = useSessionStore();
const now = useNow();

const needing = computed(() => props.overview.needing);
const several = computed(() =>
  needing.value.machines
    .slice(0, AT_MOST)
    .map((machine) => ({ machine, what: storyOf(machine, now.value).trouble!.what })),
);
const one = computed(() => {
  const machine = needing.value.machines[0]!;
  if (needing.value.count > 1) return null;
  const group = props.overview.groups.find(({ id }) => id === machine.group_id);
  const { trouble, deed } = storyOf(machine, now.value, group);
  return {
    machine,
    title: `${machine.name} ${trouble!.what}`,
    said: [since(machine, now.value), trouble!.more, group && others(group)].filter(Boolean).join(" "),
    deed: session.can("operator") && deed?.to ? { words: deed.words, to: deed.to } : null,
  };
});
</script>

<template>
  <section class="card nb-need">
    <div v-if="one" class="card-body">
      <h2>{{ one.title }}</h2>
      <p>{{ one.said }}</p>
      <div class="nb-acts">
        <RouterLink v-if="one.deed" class="btn btn-sm btn-primary" :to="one.deed.to">{{ one.deed.words }}</RouterLink>
        <RouterLink
          class="btn btn-sm"
          :class="one.deed ? 'btn-soft' : 'btn-primary'"
          :to="pageOf('machine', one.machine)"
          >See why</RouterLink
        >
      </div>
    </div>
    <div v-else class="card-body">
      <h2>{{ count(needing.count, "machine") }} need you</h2>
      <ul class="nb-rows nb-rows-tight">
        <BaseRow
          v-for="{ machine, what } in several"
          :key="machine.id"
          :name="machine.name"
          :to="pageOf('machine', machine)"
          plain
        >
          <template #picture><MachinePicture :machine="machine" size="sm" /></template>
          {{ capital(what) }}
        </BaseRow>
      </ul>
      <div v-if="needing.count > AT_MOST" class="nb-acts">
        <RouterLink class="btn btn-sm btn-soft" :to="{ name: 'machines', query: { show: 'need' } }"
          >See all of them</RouterLink
        >
      </div>
    </div>
  </section>
</template>

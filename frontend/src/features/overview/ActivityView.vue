<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, watch } from "vue";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseNothing from "@/components/BaseNothing.vue";
import BasePills from "@/components/BasePills.vue";
import BaseTile from "@/components/BaseTile.vue";
import EventRow from "@/components/EventRow.vue";
import PageBack from "@/components/PageBack.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useAsked } from "@/composables/useAsked";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import type { EventKind } from "@/content/events";
import { getInstalls } from "@/features/overview/api";
import InstallsTile from "@/features/overview/components/InstallsTile.vue";
import { useEvents } from "@/features/overview/composables/useEvents";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";
import { byDay } from "@/utils/time";

const session = useSessionStore();
const toasts = useToastsStore();
const now = useNow();

interface Shows {
  name: string;
  word?: string; // in the address
  kinds: EventKind[];
  none: string;
}
const EVERYTHING: Shows = { name: "Everything", kinds: [], none: "" };
const SHOWS: Shows[] = [
  EVERYTHING,
  { name: "Installs", word: "installs", kinds: ["started", "finished", "stopped"], none: "Nothing was installed" },
  { name: "Stopped", word: "stopped", kinds: ["stopped"], none: "Nothing has stopped" },
  { name: "Asked to boot", word: "asked", kinds: ["stranger"], none: "Only machines that you know have asked" },
];
const show = useAsked("show");
const shows = computed(() => SHOWS.find(({ word }) => word === show.value) ?? EVERYTHING);
const pills = computed(() =>
  SHOWS.map((one) => ({ to: { query: { show: one.word } }, name: one.name, on: one === shows.value })),
);

const installs = useLoad(getInstalls);
const { events, earlier, busy, error } = useEvents(() => shows.value.kinds);
const read = async (): Promise<void> => void (await Promise.all([installs.load(), events.load()]));
onMounted(read);
useKeepUp(read, 10);
watch(shows, events.load);

const days = computed(() => byDay(events.data.value?.items ?? [], now.value));
const nothingYet = computed(() => events.data.value?.kinds === EVERYTHING.kinds && !days.value.length);

async function readOn(): Promise<void> {
  if (!(await earlier()) && error.value) toasts.failed("That did not work.", error.value);
}
</script>

<template>
  <PageBack :to="{ name: 'overview' }">Overview</PageBack>
  <PageHeader
    title="What happened"
    :lead="nothingYet ? undefined : 'Every boot and every install, kept for 90 days.'"
  />
  <BaseEmptyState v-if="nothingYet" icon="clock-history" title="Nothing has happened yet">
    Every time a machine boots, installs or stops, it is written down here.
    <template v-if="session.can('operator')" #acts>
      <RouterLink class="btn btn-primary" :to="{ name: 'machines', query: { add: null } }">Add machine</RouterLink>
    </template>
  </BaseEmptyState>
  <template v-else>
    <BaseLoaded v-slot="{ data }" :of="installs" what="the installs"><InstallsTile :installs="data" /></BaseLoaded>
    <BasePills label="What to show" :pills="pills" />
    <BaseLoaded v-slot="{ data }" :of="events" what="what happened" :rows="8">
      <BaseTile v-for="one in days" :key="one.events[0]!.id" :title="one.name">
        <ul class="nb-rows nb-rows-tight">
          <EventRow v-for="event in one.events" :key="event.id" :event="event" :now="now" of-a-day />
        </ul>
      </BaseTile>
      <BaseTile v-if="!days.length">
        <BaseNothing icon="clock-history" :title="shows.none">That goes for the last 90 days.</BaseNothing>
      </BaseTile>
      <div v-if="data.next" class="text-center">
        <button type="button" class="btn btn-tile" :disabled="busy" @click="readOn">Show earlier days</button>
      </div>
    </BaseLoaded>
  </template>
</template>

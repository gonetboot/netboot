<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseNothing from "@/components/BaseNothing.vue";
import BasePills from "@/components/BasePills.vue";
import BaseTile from "@/components/BaseTile.vue";
import EventRow from "@/components/EventRow.vue";
import { useNow } from "@/composables/useNow";
import type { Events } from "@/features/overview/composables/useEvents";
import { useToastsStore } from "@/stores/toasts";
import { byDay } from "@/utils/time";

// What happened, a tile for each day, and further back as far as somebody wants to read. In the slot is what to do where
// nothing has happened yet.
const props = defineProps<{ of: Events; whose: string }>(); // whose: as in "a machine", or "one of its machines"

const { events, pills, nothing, busy } = props.of;
const now = useNow();
const days = computed(() => byDay(events.data.value?.items ?? [], now.value));

const toasts = useToastsStore();
async function earlier(): Promise<void> {
  if (!(await props.of.earlier()) && props.of.error.value) toasts.failed("That did not work.", props.of.error.value);
}
</script>

<template>
  <BaseEmptyState v-if="nothing" icon="clock-history" title="Nothing has happened yet">
    Every time {{ whose }} boots, installs or stops, it is written down here.
    <template v-if="$slots.default" #acts><slot /></template>
  </BaseEmptyState>
  <template v-else>
    <BasePills label="What to show" :pills="pills" />
    <BaseLoaded v-slot="{ data }" :of="events" what="what happened" :rows="8">
      <BaseTile v-for="one in days" :key="one.events[0]!.id" :title="one.name">
        <ul class="nb-rows nb-rows-tight">
          <EventRow v-for="event in one.events" :key="event.id" :event="event" :now="now" of-a-day />
        </ul>
      </BaseTile>
      <BaseTile v-if="!days.length">
        <BaseNothing icon="clock-history" :title="data.shows.none">That goes for the last 90 days.</BaseNothing>
      </BaseTile>
      <div v-if="data.next" class="text-center">
        <button type="button" class="btn btn-tile" :disabled="busy" @click="earlier">Show earlier days</button>
      </div>
    </BaseLoaded>
  </template>
</template>

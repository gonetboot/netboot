<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { MachineEvent } from "@/api/types";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import { EVENTS, type EventKind } from "@/content/events";
import { clock, onDay, when } from "@/utils/time";
import { capital } from "@/utils/words";

// The last that happened to a machine, on its own page, which has no need to say to whom.
defineProps<{ events: MachineEvent[]; now: Date }>();

const PICTURES: Record<EventKind, { icon: string; disc?: string }> = {
  added: { icon: "plus-lg" },
  to_install: { icon: "arrow-repeat" },
  to_start: { icon: "arrow-repeat" },
  booted: { icon: "power" },
  started: { icon: "arrow-down-short", disc: "nb-disc-now" },
  finished: { icon: "check-lg", disc: "nb-disc-ok" },
  stopped: { icon: "exclamation-lg", disc: "nb-disc-bad" },
  own_disk: { icon: "power" },
  stranger: { icon: "question-lg" },
};

function at(event: MachineEvent, now: Date): string {
  const then = new Date(event.at);
  return onDay(then, now) === "Today" ? clock(then) : when(then, now);
}
</script>

<template>
  <BaseTile title="What happened">
    <ul v-if="events.length" class="nb-rows nb-rows-tight">
      <BaseRow v-for="event in events" :key="event.id" :name="capital(EVENTS[event.kind](event))">
        <template #picture>
          <span class="nb-disc" :class="PICTURES[event.kind].disc" aria-hidden="true">
            <i class="bi" :class="`bi-${PICTURES[event.kind].icon}`"></i>
          </span>
        </template>
        <template #end>
          <time :datetime="event.at">{{ at(event, now) }}</time>
        </template>
      </BaseRow>
    </ul>
    <p v-else class="text-body-secondary">Nothing yet. What it does is written down here.</p>
  </BaseTile>
</template>

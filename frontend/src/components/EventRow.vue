<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import type { RouteLocationRaw } from "vue-router";

import type { MachineEvent } from "@/api/types";
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import { EVENTS } from "@/content/events";
import { useSessionStore } from "@/stores/session";
import { pageOf } from "@/utils/pages";
import { briefly, clock, when } from "@/utils/time";
import { capital } from "@/utils/words";

// Something that happened, as one of a list (.nb-rows-tight): to which machine, what, and when. It leads to the machine,
// which is drawn as it is doing now. One that nobody has added has no page. It is known by its MAC, and leads whoever may
// to where it is added. In a list of one day (ofADay) there is room for where it asked from.
const props = defineProps<{ event: MachineEvent; now: Date; ofADay?: boolean }>();

const session = useSessionStore();
const at = computed(() => new Date(props.event.at));
const size = computed(() => (props.ofADay ? "sm" : "xs"));
const to = computed((): RouteLocationRaw | undefined => {
  const { machine } = props.event;
  if (machine) return pageOf("machine", machine);
  return session.can("operator") ? { name: "machines", query: { add: "asked" } } : undefined;
});
</script>

<template>
  <BaseRow :name="event.machine?.name ?? event.mac" :to="to" plain>
    <template #picture>
      <MachinePicture v-if="event.machine" :machine="event.machine" :size="size" />
      <BasePicture v-else icon="plus-lg" none :size="size" />
    </template>
    {{ capital(EVENTS[event.kind](event)) }}
    <template #end>
      <span v-if="ofADay && event.address" class="d-none d-sm-inline">{{ event.address }}</span>
      <time :datetime="event.at" :title="when(at, now)">{{ ofADay ? clock(at) : briefly(at, now) }}</time>
    </template>
  </BaseRow>
</template>

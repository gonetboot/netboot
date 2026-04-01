<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { MachineEvent } from "@/api/types";
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import { EVENTS } from "@/content/events";
import { briefly, when } from "@/utils/time";
import { capital } from "@/utils/words";

// Something that happened, as one of a list (.nb-rows-tight): to which machine, what, and when. It leads to the machine,
// which is drawn as it is doing now. One that nobody has added has no page, and is known by its MAC.
const props = defineProps<{ event: MachineEvent; now: Date }>();

const at = computed(() => new Date(props.event.at));
</script>

<template>
  <BaseRow
    :name="event.machine?.name ?? event.mac"
    :to="event.machine ? { name: 'machine', params: { id: event.machine.id } } : undefined"
    plain
  >
    <template #picture>
      <MachinePicture v-if="event.machine" :machine="event.machine" size="xs" />
      <BasePicture v-else icon="plus-lg" none size="xs" />
    </template>
    {{ capital(EVENTS[event.kind](event)) }}
    <template #end>
      <time :datetime="event.at" :title="when(at, now)">{{ briefly(at, now) }}</time>
    </template>
  </BaseRow>
</template>

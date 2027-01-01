<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { MachineEvent, Named } from "@/api/types";
import BaseTile from "@/components/BaseTile.vue";
import EventRow from "@/components/EventRow.vue";
import type { Load } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { pageOf } from "@/utils/pages";

// The last that happened to the machines of a group.
defineProps<{ of: Load<MachineEvent[]>; group: Named }>();

const now = useNow();
</script>

<template>
  <BaseTile title="Lately">
    <template v-if="of.data.value?.length" #end>
      <RouterLink :to="pageOf('group-activity', group)">All of it</RouterLink>
    </template>
    <ul v-if="of.data.value?.length" class="nb-rows nb-rows-tight">
      <EventRow v-for="event in of.data.value" :key="event.id" :event="event" :now="now" />
    </ul>
    <p v-else class="text-body-secondary">
      {{ of.error.value || (of.data.value && "Nothing yet. What its machines do is written down here.") }}
    </p>
  </BaseTile>
</template>

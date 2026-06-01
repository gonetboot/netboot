<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseTile from "@/components/BaseTile.vue";
import type { Load } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { EVENTS } from "@/content/events";
import type { Part } from "@/features/overview/api";
import { endOf } from "@/utils/addresses";
import { briefly, when } from "@/utils/time";

// The last that happened to any machine, a sentence each.
defineProps<{ of: Load<Part> }>();

const now = useNow();
</script>

<template>
  <BaseTile title="Lately">
    <template v-if="of.data.value?.items.length" #end>
      <RouterLink :to="{ name: 'activity' }">All of it</RouterLink>
    </template>
    <ul v-if="of.data.value?.items.length" class="nb-late">
      <li v-for="event in of.data.value.items" :key="event.id">
        <time :datetime="event.at" :title="when(new Date(event.at), now)">{{ briefly(new Date(event.at), now) }}</time>
        <span
          ><b :title="event.machine ? undefined : event.mac">{{ event.machine?.name ?? endOf(event.mac) }}</b>
          {{ EVENTS[event.kind](event) }}</span
        >
      </li>
    </ul>
    <p v-else class="text-body-secondary">
      {{ of.error.value || (of.data.value && "Nothing yet. What machines do is written down here.") }}
    </p>
  </BaseTile>
</template>

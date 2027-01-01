<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import { useNow } from "@/composables/useNow";
import type { Overview } from "@/features/overview/api";
import { asked } from "@/features/overview/words";
import { useSessionStore } from "@/stores/session";
import { endOf } from "@/utils/addresses";

// The last machines that asked to boot and that nobody has added yet. Who stands before one knows it by the end of its
// MAC, as on its label.
defineProps<{ strangers: Overview["strangers"] }>();

const session = useSessionStore();
const now = useNow();
</script>

<template>
  <BaseTile title="Asked to boot" :note="`${strangers.count.toLocaleString('en-US')} new`">
    <ul class="nb-rows nb-rows-tight">
      <BaseRow v-for="one in strangers.items" :key="one.mac" :name="endOf(one.mac)" :title="one.mac">
        <template #picture><BasePicture icon="plus-lg" none /></template>
        {{ asked(one.times, new Date(one.last_at), now) }}
      </BaseRow>
    </ul>
    <div v-if="session.can('operator')" class="nb-acts nb-acts-one">
      <RouterLink class="btn btn-sm btn-soft" :to="{ name: 'machines', query: { add: 'asked' } }"
        >Add {{ strangers.count === 1 ? "it" : "them" }}…</RouterLink
      >
    </div>
  </BaseTile>
</template>

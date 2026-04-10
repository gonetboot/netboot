<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { Offer } from "@/features/media/api";
import { versionsOf } from "@/features/media/words";

// Every system that this server can get: those that it fetches by itself, and those that somebody has to bring an image of.
const props = defineProps<{ title: string; offers: Offer[] }>();
defineEmits<{ get: [offer: Offer] }>();

const groups = computed(() =>
  [
    { name: "Fetched from their own mirrors", offers: props.offers.filter(({ mirror }) => mirror) },
    { name: "From an image you have", offers: props.offers.filter(({ mirror }) => !mirror) },
  ].filter(({ offers }) => offers.length),
);
</script>

<template>
  <BaseTile :title="title" note="Its boot entry and its answer file come with it">
    <template v-for="group in groups" :key="group.name">
      <h3 class="nb-shop-title">{{ group.name }}</h3>
      <ul class="nb-shop">
        <BaseRow v-for="offer in group.offers" :key="offer.id" :name="offer.label">
          <template #picture><SystemPicture :system="offer.icon" size="sm" /></template>
          {{ versionsOf(offer) }}
          <template #end>
            <button
              type="button"
              class="btn btn-sm btn-soft"
              :aria-label="`Get ${offer.label}`"
              @click="$emit('get', offer)"
            >
              Get
            </button>
          </template>
        </BaseRow>
      </ul>
    </template>
  </BaseTile>
</template>

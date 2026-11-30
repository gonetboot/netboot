<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useAction } from "@/composables/useAction";
import { getNewest, type Offer, type Store } from "@/features/media/api";
import { versionsOf } from "@/features/media/words";
import { useToastsStore } from "@/stores/toasts";
import { date } from "@/utils/time";
import { some } from "@/utils/words";

// Every system that this server can get: those that it fetches by itself, and those that somebody has to bring an image of.
// Which those are is in a list, and a newer one comes only when somebody wants it.
const props = defineProps<{ title: string; store: Store }>();
const emit = defineEmits<{ get: [offer: Offer]; renewed: [] }>();

const toasts = useToastsStore();

const groups = computed(() =>
  [
    { name: "Fetched from their own mirrors", offers: props.store.items.filter(({ mirror }) => mirror) },
    { name: "From an image you have", offers: props.store.items.filter(({ mirror }) => !mirror) },
  ].filter(({ offers }) => offers.length),
);

const { run, busy, error } = useAction(async () => {
  const newest = await getNewest();
  if (newest.new.length) toasts.done(`${some(newest.new)} ${newest.new.length === 1 ? "is" : "are"} new.`);
  else if (newest.updated === props.store.updated) toasts.done("There is nothing new.");
  else toasts.done("The list is newer now, with no new system in it.");
  emit("renewed");
});
async function look(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("The newest list could not be got.", error.value);
}
</script>

<template>
  <BaseTile :title="title" note="Its boot entry and its answer file come with it">
    <template #end>
      <button type="button" :disabled="busy" @click="look">{{ busy ? "Checking…" : "Check for new systems" }}</button>
    </template>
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
    <p class="form-text">This list is from {{ date(new Date(`${store.updated}T00:00`)) }}.</p>
  </BaseTile>
</template>

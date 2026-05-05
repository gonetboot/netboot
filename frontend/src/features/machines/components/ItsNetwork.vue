<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useRouter } from "vue-router";

import AddressMap from "@/components/AddressMap.vue";
import BaseChip from "@/components/BaseChip.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import type { MachineInFull } from "@/features/machines/api";
import { cardIn } from "@/features/machines/words";
import type { NetworkInFull } from "@/features/networks/api";

// Where a machine is: its interfaces, the one that it boots over first, and that one's place on its network.
const props = defineProps<{ machine: MachineInFull; network: NetworkInFull | null }>();

const router = useRouter();
const cards = computed(() => [...props.machine.interfaces].sort((a, b) => Number(b.primary) - Number(a.primary)));
const first = computed(() => cards.value[0]!);
const on = computed(() => first.value.network);
const note = computed(() => {
  if (on.value) return `${on.value.name}, ${on.value.subnet}`;
  return first.value.address ? "On none of the networks here" : "From DHCP";
});
</script>

<template>
  <BaseTile title="Its network" :note="note">
    <template v-if="on" #end>
      <RouterLink :to="{ name: 'network', params: { id: on.id } }">Open {{ on.name }}</RouterLink>
    </template>
    <ul class="nb-rows nb-rows-tight">
      <BaseRow v-for="card in cards" :key="card.name" :name="card.address || card.name">
        <template #picture>
          <BasePicture icon="ethernet" :colour="card.address ? 'teal' : undefined" size="sm" />
        </template>
        {{ cardIn(card, on) }}
        <template v-if="card.primary && (card.address || cards.length > 1)" #end><BaseChip>Primary</BaseChip></template>
      </BaseRow>
    </ul>
    <AddressMap
      v-if="network"
      :of="network"
      :me="machine"
      @machine="(id) => router.push({ name: 'machine', params: { id } })"
    />
  </BaseTile>
</template>

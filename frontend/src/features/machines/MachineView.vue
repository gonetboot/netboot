<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getHappened, getMachine } from "@/features/machines/api";
import MachineDetail from "@/features/machines/components/MachineDetail.vue";
import { getNetwork, type NetworkInFull } from "@/features/networks/api";

const props = defineProps<{ id: string }>();

// Everything comes at once, so that nothing on the page is moved by what comes after it.
const page = useLoad(async () => {
  const [machine, happened] = await Promise.all([getMachine(props.id), getHappened(props.id)]);
  const on = machine.interfaces.find(({ primary }) => primary)?.network;
  return { machine, happened, network: on ? await mapOf(on.id) : null };
});

// Thousands can have an address on its network, so that is not read as often as the rest. The page goes without the map when
// that can't be read: the address is there in words.
const MAP_MS = 30_000;
let map: { id: number; at: number; network: NetworkInFull | null } | undefined;
async function mapOf(id: number): Promise<NetworkInFull | null> {
  if (map?.id !== id || Date.now() - map.at >= MAP_MS)
    map = { id, at: Date.now(), network: await getNetwork(String(id)).catch(() => null) };
  return map.network;
}

onMounted(page.load);
useKeepUp(page.load, 5);
usePageTitle(computed(() => page.data.value?.machine.name ?? ""));
</script>

<template>
  <PageBack find :to="{ name: 'machines' }">Machines</PageBack>
  <BaseLoaded v-slot="{ data }" :of="page" what="the machine">
    <MachineDetail :of="data" @changed="page.load" />
  </BaseLoaded>
</template>

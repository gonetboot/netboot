<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { getNetworks } from "@/features/networks/api";
import AddNetwork from "@/features/networks/components/AddNetwork.vue";
import NetworkTile from "@/features/networks/components/NetworkTile.vue";
import { useSessionStore } from "@/stores/session";

const session = useSessionStore();
const may = computed(() => session.can("operator"));

const networks = useLoad(getNetworks);
onMounted(networks.load);
useKeepUp(networks.load, 10);

const adding = ref(false);
</script>

<template>
  <PageHeader find title="Networks" lead="The addresses your machines have. Each square is one.">
    <button v-if="may" type="button" class="btn btn-primary" @click="adding = true">Add network</button>
  </PageHeader>
  <BaseLoaded v-slot="{ data }" :of="networks" what="the networks">
    <NetworkTile v-for="network in data" :key="network.id" :network="network" />
    <BaseEmptyState v-if="!data.length" icon="diagram-3" title="No networks yet">
      Machines get their address from your own DHCP server until you add one.
      <template v-if="may">
        Add a network to give machines an address of their own, or to have Netboot give out addresses.
      </template>
      <template v-if="may" #acts>
        <button type="button" class="btn btn-primary" @click="adding = true">Add network</button>
      </template>
    </BaseEmptyState>
  </BaseLoaded>
  <AddNetwork v-if="adding" @close="adding = false" @added="networks.load" />
</template>

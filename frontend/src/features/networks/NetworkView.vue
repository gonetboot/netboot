<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useItsName } from "@/composables/useItsName";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { getNetwork } from "@/features/networks/api";
import NetworkDetail from "@/features/networks/components/NetworkDetail.vue";

const props = defineProps<{ id: number }>();

const network = useLoad(() => getNetwork(props.id));
onMounted(network.load);
useKeepUp(network.load, 10);
useItsName(props.id, () => network.data.value?.name);
</script>

<template>
  <PageBack find :to="{ name: 'networks' }">Networks</PageBack>
  <BaseLoaded v-slot="{ data }" :of="network" what="the network">
    <NetworkDetail :network="data" @changed="network.load" />
  </BaseLoaded>
</template>

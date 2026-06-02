<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getNetwork } from "@/features/networks/api";
import NetworkDetail from "@/features/networks/components/NetworkDetail.vue";

const props = defineProps<{ id: string }>();

const network = useLoad(() => getNetwork(props.id));
onMounted(network.load);
useKeepUp(network.load, 10);
usePageTitle(computed(() => network.data.value?.name ?? ""));
</script>

<template>
  <PageBack find :to="{ name: 'networks' }">Networks</PageBack>
  <BaseLoaded v-slot="{ data }" :of="network" what="the network">
    <NetworkDetail :network="data" @changed="network.load" />
  </BaseLoaded>
</template>

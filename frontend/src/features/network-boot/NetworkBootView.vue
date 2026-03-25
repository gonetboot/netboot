<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { getNetworkBoot } from "@/features/network-boot/api";
import NetworkBootDetail from "@/features/network-boot/components/NetworkBootDetail.vue";

const boot = useLoad(getNetworkBoot);
onMounted(boot.load);
useKeepUp(boot.load, 10);
</script>

<template>
  <PageHeader title="Network boot" lead="How a machine finds this server when it asks to boot." />
  <BaseLoaded v-slot="{ data }" :of="boot" what="the settings">
    <NetworkBootDetail :boot="data" @changed="boot.load" />
  </BaseLoaded>
</template>

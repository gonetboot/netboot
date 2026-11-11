<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useLoad } from "@/composables/useLoad";
import { getGeneral, getHttps } from "@/features/server-settings/api";
import GeneralDetail from "@/features/server-settings/components/GeneralDetail.vue";

const settings = useLoad(async () => {
  const [general, https] = await Promise.all([getGeneral(), getHttps()]);
  return { general, https };
});
onMounted(settings.load);
</script>

<template>
  <PageHeader title="General" lead="How machines reach this server, and what it is running on." />
  <BaseLoaded v-slot="{ data }" :of="settings" what="the settings">
    <GeneralDetail v-bind="data" @changed="settings.load" />
  </BaseLoaded>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useLoad } from "@/composables/useLoad";
import { getGeneral } from "@/features/server-settings/api";
import GeneralDetail from "@/features/server-settings/components/GeneralDetail.vue";

const general = useLoad(getGeneral);
onMounted(general.load);
</script>

<template>
  <PageHeader title="General" lead="How machines reach this server, and what it is running on." />
  <BaseLoaded v-slot="{ data }" :of="general" what="the settings">
    <GeneralDetail :general="data" @changed="general.load" />
  </BaseLoaded>
</template>

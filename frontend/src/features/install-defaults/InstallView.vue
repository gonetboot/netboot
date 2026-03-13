<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useLoad } from "@/composables/useLoad";
import { getDefaults } from "@/features/install-defaults/api";
import InstallDetail from "@/features/install-defaults/components/InstallDetail.vue";

const defaults = useLoad(getDefaults);
onMounted(defaults.load);
</script>

<template>
  <PageHeader
    title="Install defaults"
    lead="What every machine is given, unless its boot entry, its group or the machine itself says otherwise."
  />
  <BaseLoaded v-slot="{ data }" :of="defaults" what="the install defaults">
    <InstallDetail :defaults="data" @changed="defaults.load" />
  </BaseLoaded>
</template>

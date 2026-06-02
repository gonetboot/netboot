<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { getInstalls } from "@/features/overview/api";
import EventDays from "@/features/overview/components/EventDays.vue";
import InstallsTile from "@/features/overview/components/InstallsTile.vue";
import { useEvents } from "@/features/overview/composables/useEvents";
import { useSessionStore } from "@/stores/session";

const session = useSessionStore();

const all = useEvents();
const { nothing } = all;
const installs = useLoad(getInstalls);
onMounted(installs.load);
useKeepUp(installs.load, 10);
</script>

<template>
  <PageBack find :to="{ name: 'overview' }">Overview</PageBack>
  <PageHeader title="What happened" :lead="nothing ? undefined : 'Every boot and every install, kept for 90 days.'" />
  <BaseLoaded v-if="!nothing" v-slot="{ data }" :of="installs" what="the installs">
    <InstallsTile :installs="data" />
  </BaseLoaded>
  <EventDays :of="all" whose="a machine">
    <RouterLink v-if="session.can('operator')" class="btn btn-primary" :to="{ name: 'machines', query: { add: null } }"
      >Add machine</RouterLink
    >
  </EventDays>
</template>

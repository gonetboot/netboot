<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { getSystems } from "@/features/media/api";
import { getEvents, getInstalls, getOverview } from "@/features/overview/api";
import OverviewBoard from "@/features/overview/components/OverviewBoard.vue";
import { lastly } from "@/features/overview/words";
import { useSessionStore } from "@/stores/session";
import { day, greeting } from "@/utils/time";

const session = useSessionStore();
const now = useNow();

const overview = useLoad(getOverview);
const systems = useLoad(getSystems);
const events = useLoad(() => getEvents({ kinds: [], limit: 4 }));
const installs = useLoad(getInstalls);
const read = async (): Promise<void> =>
  void (await Promise.all([overview, systems, events, installs].map(({ load }) => load())));
onMounted(read);
useKeepUp(read, 10);

const lead = computed(() => {
  const { installing, last_installed: last } = overview.data.value ?? {};
  return last && !installing?.count ? lastly(last, now.value) : day(now.value);
});
</script>

<template>
  <PageHeader :title="`${greeting(now)}, ${session.me?.username}`" :lead="lead">
    <RouterLink v-if="session.can('operator')" class="btn btn-primary" :to="{ name: 'machines', query: { add: null } }"
      >Add machine</RouterLink
    >
  </PageHeader>
  <BaseLoaded v-slot="{ data }" :of="overview" what="how everything is">
    <OverviewBoard :overview="data" :systems="systems.data.value ?? []" :events="events" :installs="installs" />
  </BaseLoaded>
</template>

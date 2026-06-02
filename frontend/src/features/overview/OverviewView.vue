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
import { steps } from "@/features/overview/first";
import { lastly } from "@/features/overview/words";
import { useSessionStore } from "@/stores/session";
import { useStatusStore } from "@/stores/status";
import { day, greeting } from "@/utils/time";

const session = useSessionStore();
const status = useStatusStore();
const now = useNow();

const overview = useLoad(getOverview);
const systems = useLoad(getSystems);
const events = useLoad(() => getEvents({ kinds: [], limit: 4 }));
const installs = useLoad(getInstalls);
const read = async (): Promise<void> =>
  void (await Promise.all([overview, systems, events, installs].map(({ load }) => load())));
onMounted(read);
useKeepUp(read, 10);

const first = computed(() => overview.data.value?.begun === false); // no machine has booted from here yet
const title = computed(() => `${first.value ? "Welcome" : greeting(now.value)}, ${session.me?.username}`);
const lead = computed(() => {
  const { value: all } = overview.data;
  if (all && first.value) {
    const done = steps({ overview: all, systems: [], status: status.status }).every(({ state }) => state === "done");
    return done
      ? "All is ready. Start a machine from the network, and it installs itself."
      : "Four things, and the first machine installs itself.";
  }
  return all?.last_installed && !all.installing.count ? lastly(all.last_installed, now.value) : day(now.value);
});
</script>

<template>
  <PageHeader :title="title" :lead="lead" :find="!first">
    <RouterLink
      v-if="session.can('operator') && !first"
      class="btn btn-primary"
      :to="{ name: 'machines', query: { add: null } }"
      >Add machine</RouterLink
    >
  </PageHeader>
  <BaseLoaded v-slot="{ data }" :of="overview" what="how everything is">
    <OverviewBoard :overview="data" :systems="systems.data.value ?? []" :events="events" :installs="installs" />
  </BaseLoaded>
</template>

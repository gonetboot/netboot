<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseNothing from "@/components/BaseNothing.vue";
import BasePills, { type Pill } from "@/components/BasePills.vue";
import BaseSwitch from "@/components/BaseSwitch.vue";
import BaseTile from "@/components/BaseTile.vue";
import FindField from "@/components/FindField.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useAsked } from "@/composables/useAsked";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { getLog, type Level } from "@/features/server-settings/api";
import { exactly } from "@/utils/time";
import { capital } from "@/utils/words";

const now = useNow();

const level = useAsked("level");
const boots = useAsked("boots");
const search = useAsked("search");
const requests = useAsked("requests");
const withRequests = computed({
  get: () => requests.value === "true",
  set: (on) => (requests.value = on ? "true" : ""),
});
const bad = computed(() => level.value === "warn");
const booting = computed(() => boots.value === "true");

const log = useLoad(() =>
  getLog({ bad: bad.value, boots: booting.value, search: search.value, requests: withRequests.value }),
);
onMounted(log.load);
watch([bad, booting, search, withRequests], log.load);

const keepsUp = ref(true);
useKeepUp(log.load, 3, () => keepsUp.value);

const pills = computed((): Pill[] => {
  const to = (asked: { level?: string; boots?: string }): Pill["to"] => ({
    query: { ...asked, search: search.value || undefined, requests: requests.value || undefined },
  });
  return [
    { to: to({}), name: "Everything", on: !bad.value && !booting.value },
    { to: to({ boots: "true" }), name: "Machines that boot", on: booting.value },
    { to: to({ level: "warn" }), name: "Warnings and errors", count: log.data.value?.bad, on: bad.value },
  ];
});

const LOOKS: Record<Level, { icon: string; disc?: string; said?: string }> = {
  debug: { icon: "info-lg" },
  info: { icon: "info-lg" },
  warn: { icon: "exclamation-lg", disc: "nb-disc-warn", said: "Warning: " },
  error: { icon: "x-lg", disc: "nb-disc-bad", said: "Error: " },
};

const nothing = computed(() => {
  if (search.value)
    return {
      title: "Nothing it has said lately matches",
      more: "It keeps the last few thousand lines. Look for a part of a name, a MAC or an address.",
    };
  if (bad.value)
    return {
      title: "No warnings and no errors",
      more: "It keeps the last few thousand lines, and there are none in them.",
    };
  if (booting.value)
    return {
      title: "No machine has booted lately",
      more: "Each step of one that boots over the network is here, however little it logs otherwise.",
    };
  return { title: "It has said nothing yet", more: "How much it logs is under General." };
});
</script>

<template>
  <PageHeader title="Logs" lead="What this server has said lately, newest first." />
  <div class="nb-over-list">
    <BasePills label="How much to show" :pills="pills" />
    <BaseSwitch v-if="!booting" v-model="withRequests" label="Web requests" />
    <BaseSwitch v-model="keepsUp" label="Keep up" />
  </div>
  <BaseLoaded v-slot="{ data }" :of="log" what="the log">
    <BaseTile>
      <FindField v-model="search" label="Look for" placeholder="A MAC, a machine, anything it said" />
      <ul v-if="data.items.length" class="nb-log">
        <li v-for="line in data.items" :key="line.id">
          <time :datetime="line.at">{{ exactly(new Date(line.at), now) }}</time>
          <span class="nb-disc" :class="LOOKS[line.level].disc" aria-hidden="true">
            <i class="bi" :class="`bi-${LOOKS[line.level].icon}`"></i>
          </span>
          <div>
            <b
              ><span v-if="LOOKS[line.level].said" class="visually-hidden">{{ LOOKS[line.level].said }}</span
              >{{ capital(line.message) }}</b
            >
            <code v-if="line.details">{{ line.details }}</code>
          </div>
        </li>
      </ul>
      <BaseNothing v-else icon="search" :title="nothing.title">{{ nothing.more }}</BaseNothing>
    </BaseTile>
  </BaseLoaded>
</template>

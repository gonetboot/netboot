<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import type { Installs } from "@/features/overview/api";
import InstallBars from "@/features/overview/components/InstallBars.vue";

// How installs went lately: so many finished and stopped, how long one takes, and when they were.
const props = defineProps<{ installs: Installs }>();

const sum = (of: "finished" | "stopped"): string =>
  props.installs.days.reduce((all, day) => all + day[of], 0).toLocaleString("en-US");
const figures = computed(() => {
  const all = [
    { figure: sum("finished"), what: "finished" },
    { figure: sum("stopped"), what: "stopped" },
  ];
  const { usual_minutes: minutes } = props.installs;
  return minutes ? [...all, { figure: `${minutes.toLocaleString("en-US")} min`, what: "to install, usually" }] : all;
});
</script>

<template>
  <BaseTile :title="`Installs, last ${installs.days.length} days`">
    <p class="nb-figures">
      <span v-for="{ figure, what } in figures" :key="what"
        ><b>{{ figure }}</b> {{ what }}</span
      >
    </p>
    <InstallBars :days="installs.days" :dates="4" />
  </BaseTile>
</template>

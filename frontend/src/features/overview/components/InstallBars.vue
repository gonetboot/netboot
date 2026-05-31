<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { InstallDay } from "@/features/overview/api";
import { shortDate } from "@/utils/time";
import { count } from "@/utils/words";

// How many installs finished on each of the last days, a bar for each. The one that is pointed at says so in words, and
// whoever has the page read out has a table of them.
const props = defineProps<{ days: InstallDay[]; dates: number }>(); // dates: how many stand under it

const most = computed(() => Math.max(1, ...props.days.map(({ finished }) => finished)));
const bars = computed(() =>
  props.days.map((day, i) => ({
    ...day,
    name: i === props.days.length - 1 ? "Today" : shortDate(new Date(`${day.date}T12:00`)),
    height: `${(100 * day.finished) / most.value}%`,
    tells:
      [day.finished && count(day.finished, "install"), day.stopped && `${day.stopped} stopped`]
        .filter(Boolean)
        .join(", ") || "none",
  })),
);
const under = computed(() => {
  const step = props.days.length / (props.dates - 1);
  return Array.from({ length: props.dates }, (_, i) => bars.value[Math.round(i * step)] ?? bars.value.at(-1)!);
});
</script>

<template>
  <div class="nb-bars" aria-hidden="true">
    <i
      v-for="bar in bars"
      :key="bar.date"
      :class="{ 'nb-bars-none': !bar.finished }"
      :style="{ '--tall': bar.height }"
      :data-tells="`${bar.name}: ${bar.tells}`"
    ></i>
  </div>
  <div class="nb-axis" aria-hidden="true">
    <span v-for="bar in under" :key="bar.date">{{ bar.name }}</span>
  </div>
  <div class="visually-hidden">
    <table>
      <caption>
        The days of the last
        {{
          days.length
        }}
        on which an install ended
      </caption>
      <thead>
        <tr>
          <th scope="col">Day</th>
          <th scope="col">Finished</th>
          <th scope="col">Stopped</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="bar in bars.filter(({ finished, stopped }) => finished || stopped)" :key="bar.date">
          <th scope="row">{{ bar.name }}</th>
          <td>{{ bar.finished }}</td>
          <td>{{ bar.stopped }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

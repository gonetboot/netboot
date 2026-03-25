<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { useAction } from "@/composables/useAction";
import { tryAgain, type NetworkBoot } from "@/features/network-boot/api";
import { notRunning, type Failed } from "@/features/network-boot/words";
import { useToastsStore } from "@/stores/toasts";
import { listed } from "@/utils/words";

// What is meant to run and does not: why, and a way to try again for whoever has put that right.
const props = defineProps<{ boot: NetworkBoot }>();
const emit = defineEmits<{ changed: [] }>();

const failed = computed(() => notRunning(props.boot));
const are = (some: Failed[]): string => `${listed(some.map(({ name }) => name))} ${some.length > 1 ? "are" : "is"}`;

const toasts = useToastsStore();
const { run, busy, error } = useAction(async () => {
  const tried = failed.value;
  const left = notRunning(await tryAgain());
  if (left.length) toasts.failed(`${are(left)} still not running.`, left[0]?.why);
  else toasts.done(`${are(tried)} running.`);
  emit("changed");
});
async function start(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("That did not work.", error.value);
}
</script>

<template>
  <section v-if="failed.length" class="card nb-need" role="alert">
    <div class="card-body">
      <h2>{{ are(failed) }} not running</h2>
      <p v-for="{ name, why, still } in failed" :key="name">
        <template v-if="failed.length > 1">{{ name }}: </template>{{ why }} {{ still }}
      </p>
      <div class="nb-acts">
        <button type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="start">Try again</button>
        <RouterLink class="btn btn-sm btn-soft" :to="{ name: 'settings-logs' }">See the log</RouterLink>
      </div>
    </div>
  </section>
</template>

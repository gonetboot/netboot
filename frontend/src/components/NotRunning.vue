<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useAction } from "@/composables/useAction";
import { useSessionStore } from "@/stores/session";
import { useStatusStore } from "@/stores/status";
import { useToastsStore } from "@/stores/toasts";
import { are, type Failed } from "@/utils/running";

// What is meant to run and does not: why, and a way to try again for whoever has put that right. Where a page says what
// that means for the machines, it is the title, and in the slot is what else can be done about it from there.
const props = defineProps<{ failed: Failed[]; means?: string }>();
const emit = defineEmits<{ changed: [] }>();

const session = useSessionStore();
const status = useStatusStore();
const toasts = useToastsStore();
const { run, busy, error } = useAction(async () => {
  const tried = props.failed;
  const left = await status.tryAgain();
  if (left.length) toasts.failed(`${are(left)} still not running.`, left[0]?.why);
  else toasts.done(`${are(tried)} running.`);
  emit("changed");
});
async function start(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("That did not work.", error.value);
}
</script>

<template>
  <section class="card nb-need" role="alert">
    <div class="card-body">
      <h2>{{ means ?? `${are(failed)} not running` }}</h2>
      <p v-for="one in failed" :key="one.name">
        <template v-if="means">{{ one.name }} is not running. </template>
        <template v-else-if="failed.length > 1">{{ one.name }}: </template>{{ one.why }} {{ one.still }}
      </p>
      <div v-if="session.can('admin')" class="nb-acts">
        <button type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="start">Try again</button>
        <slot />
        <RouterLink class="btn btn-sm btn-soft" :to="{ name: 'settings-logs' }">See the log</RouterLink>
      </div>
    </div>
  </section>
</template>

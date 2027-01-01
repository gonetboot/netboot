<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { Machine } from "@/api/types";
import { useAction } from "@/composables/useAction";
import { didFinish } from "@/features/machines/api";
import { useToastsStore } from "@/stores/toasts";

// For whoever has seen that a machine is installed, though its installer never said so.
const props = defineProps<{ machine: Machine }>();
const emit = defineEmits<{ changed: [] }>();

const toasts = useToastsStore();
const { run, busy, error } = useAction(async () => {
  await didFinish(props.machine.id);
  toasts.done(`${props.machine.name} counts as installed.`, "It boots from its own disk.");
});
async function say(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("That did not work.", error.value);
  emit("changed");
}
</script>

<template>
  <button type="button" class="btn btn-sm" :disabled="busy" @click="say">It did finish</button>
</template>

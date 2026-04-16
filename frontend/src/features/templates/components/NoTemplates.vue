<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { getStarters, putBack } from "@/features/templates/api";
import { useToastsStore } from "@/stores/toasts";
import { count } from "@/utils/words";

// The list with nothing in it. Those that Netboot comes with were deleted then, and can be had again.
const props = defineProps<{ may: boolean }>();
const emit = defineEmits<{ added: []; write: [] }>();

const toasts = useToastsStore();

const starters = useLoad(getStarters);
onMounted(() => (props.may ? starters.load() : undefined));
const gone = computed(() => (starters.data.value?.templates ?? []).filter(({ state }) => state === "gone"));

const { run, busy, error } = useAction(async () => {
  await putBack(gone.value.map(({ name }) => name));
  toasts.done("The starter files are here again.");
  emit("added");
});
async function add(): Promise<void> {
  if (!(await run())) toasts.failed("They are not added.", error.value);
}
</script>

<template>
  <BaseEmptyState icon="file-earmark-code" title="No templates yet">
    A system with no answer file installs too, but it stops at every question and waits for somebody at its screen.
    <template v-if="may" #acts>
      <button v-if="gone.length" type="button" class="btn btn-primary" :disabled="busy" @click="add">
        Add the {{ count(gone.length, "starter file") }}
      </button>
      <button type="button" class="btn btn-soft" @click="emit('write')">Write one</button>
    </template>
  </BaseEmptyState>
</template>

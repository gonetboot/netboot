<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseWindow from "@/components/BaseWindow.vue";
import type { FileInFull } from "@/features/templates/api";
import IncluderRow from "@/features/templates/components/IncluderRow.vue";
import { included, usedBy, uses } from "@/features/templates/words";

// Why a file stays: it is chosen for something that boots, or others include it.
const props = defineProps<{ file: FileInFull }>();
defineEmits<{ close: [] }>();

const lead = computed(() => {
  if ("included_by" in props.file) {
    if (props.file.for_windows) return `${included(props.file)}, for each of these. Take their answer file away first.`;
    return `${included(props.file)}. Take that line out first.`;
  }
  return `${uses(props.file)}. Choose another answer file there first.`;
});
const by = computed(() => ("included_by" in props.file ? props.file.included_by : usedBy(props.file)));
</script>

<template>
  <BaseWindow :title="`${file.name} can’t be deleted yet`" :lead="lead" @close="$emit('close')">
    <ul class="nb-rows nb-rows-tight">
      <IncluderRow v-for="one in by" :key="`${one.kind} ${one.id}`" :by="one" />
    </ul>
    <template #foot>
      <button type="button" class="btn btn-primary" @click="$emit('close')">Close</button>
    </template>
  </BaseWindow>
</template>

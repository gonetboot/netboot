<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseRow from "@/components/BaseRow.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { FileInFull, TemplateInFull } from "@/features/templates/api";
import IncluderRow from "@/features/templates/components/IncluderRow.vue";
import { included } from "@/features/templates/words";
import { count } from "@/utils/words";

// Why a file stays: boot entries use it, or others include it.
const props = defineProps<{ file: FileInFull }>();
defineEmits<{ close: [] }>();

const lead = computed(() => {
  if ("included_by" in props.file) {
    if (props.file.for_windows) return `${included(props.file)}, for each of these. Take their answer file away first.`;
    return `${included(props.file)}. Take that line out first.`;
  }
  const n = props.file.boot_entries.length;
  return n === 1
    ? "A boot entry uses it. Give the entry another answer file first."
    : `${count(n, "boot entry", "boot entries")} use it. Give them another answer file first.`;
});

function boots({ machines }: TemplateInFull, entry: number): string {
  const n = machines.filter(({ boot_entry_id }) => boot_entry_id === entry).length;
  return n ? `${count(n, "machine")} ${n === 1 ? "boots" : "boot"} it` : "Nobody boots it";
}
</script>

<template>
  <BaseWindow :title="`${file.name} can’t be deleted yet`" :lead="lead" @close="$emit('close')">
    <ul class="nb-rows nb-rows-tight">
      <template v-if="'included_by' in file">
        <IncluderRow v-for="by in file.included_by" :key="`${by.kind} ${by.id}`" :by="by" />
      </template>
      <template v-else>
        <BaseRow
          v-for="entry in file.boot_entries"
          :key="entry.id"
          :name="entry.name"
          :to="{ name: 'boot-entry', params: { id: entry.id } }"
        >
          <template #picture><SystemPicture :system="entry.icon" size="sm" /></template>
          {{ boots(file, entry.id) }}
        </BaseRow>
      </template>
    </ul>
    <template #foot>
      <button type="button" class="btn btn-primary" @click="$emit('close')">Close</button>
    </template>
  </BaseWindow>
</template>

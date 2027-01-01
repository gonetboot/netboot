<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import BaseRow from "@/components/BaseRow.vue";
import { formatName } from "@/content/formats";
import type { Snippet } from "@/features/templates/api";
import FilePicture from "@/features/templates/components/FilePicture.vue";
import { whoIncludes } from "@/features/templates/words";
import { pageOf } from "@/utils/pages";

const props = defineProps<{ snippet: Snippet }>();

const where = computed(() => {
  const { for_windows, included_by } = props.snippet;
  if (for_windows) return "For Windows";
  return included_by.length ? `In ${whoIncludes(included_by)}` : "In nothing yet";
});
</script>

<template>
  <BaseRow :name="snippet.name" :to="pageOf('snippet', snippet)" under>
    <template #picture><FilePicture kind="snippet" size="sm" /></template>
    {{ snippet.comment }}
    <template #end>
      <BaseChip class="d-none d-sm-inline-flex">{{ formatName(snippet.format) }}</BaseChip>
      <span class="text-nowrap">{{ where }}</span>
    </template>
  </BaseRow>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import type { RouteLocationRaw } from "vue-router";

import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import SheetPicture from "@/components/SheetPicture.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { forWhom, pictureOf, type Format } from "@/content/formats";
import type { Includer } from "@/features/templates/api";

// One of what includes a snippet: another file, or something whose script or command line does.
const props = defineProps<{ by: Includer }>();

const ROUTES: Record<Includer["kind"], string> = {
  template: "template",
  snippet: "snippet",
  boot_entry: "boot-entry",
  group: "group",
  machine: "machine",
};
const to = computed((): RouteLocationRaw => ({ name: ROUTES[props.by.kind], params: { id: props.by.id } }));
const says = computed(() => {
  const { kind, format, system } = props.by;
  if (kind === "template") return forWhom(format as Format, system);
  return { snippet: "A snippet", boot_entry: "A boot entry", group: "A group", machine: "A machine" }[kind];
});
</script>

<template>
  <BaseRow :name="by.name" :to="to">
    <template #picture>
      <SheetPicture v-if="by.kind === 'template'" :system="pictureOf(by.format as Format, by.system)" size="sm" />
      <SystemPicture v-else-if="by.kind === 'boot_entry'" :system="by.system" size="sm" />
      <BasePicture v-else-if="by.kind === 'group'" icon="collection" colour="violet" size="sm" />
      <BasePicture v-else :icon="by.kind === 'snippet' ? 'puzzle' : 'hdd'" size="sm" />
    </template>
    {{ says }}
  </BaseRow>
</template>

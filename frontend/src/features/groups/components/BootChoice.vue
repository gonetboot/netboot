<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { BootEntry } from "@/api/types";
import BasePicture from "@/components/BasePicture.vue";
import PictureChoice, { type Choice } from "@/components/PictureChoice.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { Load } from "@/composables/useLoad";
import type { Group } from "@/features/groups/api";

// What the machines of a group boot, picked by its icon: one for all of them, or nothing (0), and then each decides for
// itself. What is not finished can be picked already. Until the entries are known there is the one that is saved.
const props = defineProps<{
  entries: Load<BootEntry[]>;
  saved?: Group["boot_entry"];
  bare?: boolean; // what it is stands over it already
  wrong?: string;
}>();
const chosen = defineModel<number>({ required: true });

const choices = computed((): (Choice<number> & { icon?: string })[] => {
  const known = props.entries.data.value?.map(({ id, name, icon, lacks }) => ({
    value: id,
    name,
    icon,
    says: lacks.length ? "Incomplete" : undefined,
  }));
  const saved = props.saved ? [{ value: props.saved.id, name: props.saved.name, icon: props.saved.icon }] : [];
  return [{ value: 0, name: "Each decides", says: "for itself" }, ...(known ?? saved)];
});
const help = computed(() =>
  props.entries.data.value?.length === 0
    ? "There is nothing to boot yet. Each boot entry that is added can be chosen here."
    : "",
);
</script>

<template>
  <PictureChoice
    v-slot="{ choice }"
    v-model="chosen"
    label="What they boot"
    :bare="bare"
    :choices="choices"
    :help="help"
    :wrong="wrong || entries.error.value"
  >
    <SystemPicture v-if="choice.icon" :system="choice.icon" />
    <BasePicture v-else icon="slash-lg" none />
  </PictureChoice>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { BootEntry, Named } from "@/api/types";
import BasePicture from "@/components/BasePicture.vue";
import PictureChoice, { type Choice } from "@/components/PictureChoice.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { Load } from "@/composables/useLoad";

// What a machine boots, or all of a group, picked by its icon. The first choice is to name nothing here (0), and what comes
// of that is for whoever draws this to say (none). It may have a picture of its own, in the slot. What is not finished can
// be picked already. Until the entries are known there is the one that is saved.
const props = defineProps<{
  label: string;
  bare?: boolean; // what it is stands over it already
  none: Omit<Choice<number>, "value">;
  entries: Load<BootEntry[]>;
  saved?: (Named & { icon: string }) | null;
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
  return [{ value: 0, ...props.none }, ...(known ?? saved)];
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
    :label="label"
    :bare="bare"
    :choices="choices"
    :help="help"
    :wrong="wrong || entries.error.value"
  >
    <SystemPicture v-if="choice.icon" :system="choice.icon" />
    <slot v-else name="none"><BasePicture icon="slash-lg" none /></slot>
  </PictureChoice>
</template>

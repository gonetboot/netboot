<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Machine, Named } from "@/api/types";
import BaseApp from "@/components/BaseApp.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import MachineApp from "@/components/MachineApp.vue";
import { pageOf } from "@/utils/pages";

// Why something can't be deleted yet: machines still need it, and sometimes groups. These are some of them, and how many
// more there are. The lead says what has to be done first, and a button that helps with it can stand beside Close (foot).
const props = withDefaults(defineProps<{ title: string; lead: string; machines: Machine[]; groups?: Named[] }>(), {
  groups: () => [],
});
defineEmits<{ close: [] }>();

const AT_MOST = 8;
const all = computed(() => props.groups.length + props.machines.length);
const room = computed(() => (all.value > AT_MOST ? AT_MOST - 1 : AT_MOST));
const shown = computed(() => ({
  groups: props.groups.slice(0, room.value).map((group) => ({
    ...group,
    machines: props.machines.filter(({ group_id }) => group_id === group.id),
  })),
  machines: props.machines.slice(0, Math.max(room.value - props.groups.length, 0)),
}));
</script>

<template>
  <BaseWindow class="nb-window-md" :title="title" :lead="lead" @close="$emit('close')">
    <div class="nb-soft nb-apps nb-apps-four" :class="{ 'nb-apps-six': all === 5 || all === 6 }">
      <BaseApp
        v-for="group in shown.groups"
        :key="`group ${group.id}`"
        :name="group.name"
        word="The group"
        :to="pageOf('group', group)"
      >
        <FolderPicture :machines="group.machines" size="sm" />
      </BaseApp>
      <MachineApp v-for="machine in shown.machines" :key="machine.id" :machine="machine" bare />
      <BaseApp v-if="all > room" name="and more">
        <span class="nb-ico nb-ico-more">+{{ (all - room).toLocaleString("en-US") }}</span>
      </BaseApp>
    </div>
    <template #foot>
      <button type="button" class="btn" :class="$slots.foot ? 'btn-soft' : 'btn-primary'" @click="$emit('close')">
        Close
      </button>
      <slot name="foot" />
    </template>
  </BaseWindow>
</template>

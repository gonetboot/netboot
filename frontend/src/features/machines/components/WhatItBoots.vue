<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import SheetPicture from "@/components/SheetPicture.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { METHODS } from "@/content/methods";
import type { MachineInFull } from "@/features/machines/api";
import { useSessionStore } from "@/stores/session";

// What a machine boots, whoever chose that, and what answers its installer.
const props = defineProps<{ machine: MachineInFull }>();
defineEmits<{ sent: [] }>();

const session = useSessionStore();
const entry = computed(() => props.machine.boot_entry);
</script>

<template>
  <BaseTile v-if="entry" title="What it boots" :note="machine.own_choice ? 'Its own choice' : 'As its group says'">
    <ul class="nb-rows nb-rows-tight">
      <BaseRow :name="entry.name" :to="{ name: 'boot-entry', params: { id: entry.id } }">
        <template #picture><SystemPicture :system="machine.icon" size="sm" /></template>
        {{ METHODS[entry.method].name }}
      </BaseRow>
      <BaseRow
        v-if="entry.template"
        :name="entry.template.name"
        :to="{ name: 'template', params: { id: entry.template.id } }"
      >
        <template #picture><SheetPicture :system="machine.icon" size="sm" /></template>
        Its answer file
      </BaseRow>
    </ul>
    <div v-if="session.can('operator') && entry.template && !entry.lacks.length" class="nb-acts">
      <button type="button" class="btn btn-sm btn-soft" @click="$emit('sent')">
        <i class="bi bi-eye" aria-hidden="true"></i>See what it is sent
      </button>
    </div>
  </BaseTile>
</template>

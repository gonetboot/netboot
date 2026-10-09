<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import SheetPicture from "@/components/SheetPicture.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { pictureOf } from "@/content/formats";
import type { GroupInFull } from "@/features/groups/api";
import { toRead } from "@/utils/values";

// What the machines of a group boot, and what it adds, for whoever may look and not change it. Of the secrets among its
// variables they are only sent the names.
const props = defineProps<{ group: GroupInFull }>();

const told = computed(() => toRead(props.group.variables, props.group.hidden_variables));
</script>

<template>
  <BaseTile title="What they boot" note="A machine that names its own still has its own">
    <ul class="nb-rows">
      <BaseRow
        v-if="group.boot_entry"
        :name="group.boot_entry.name"
        :to="{ name: 'boot-entry', params: { id: group.boot_entry.id } }"
      >
        <template #picture><SystemPicture :system="group.boot_entry.icon" size="sm" /></template>
      </BaseRow>
      <BaseRow v-else name="Each decides for itself">
        <template #picture><BasePicture icon="slash-lg" none size="sm" /></template>
      </BaseRow>
      <BaseRow
        v-if="group.template"
        :name="group.template.name"
        :to="{ name: 'template', params: { id: group.template.id } }"
      >
        <template #picture><SheetPicture :system="pictureOf(group.template.format, '')" size="sm" /></template>
        Their answer file
      </BaseRow>
    </ul>
  </BaseTile>
  <BaseTile title="What it adds" note="On top of the boot entry, and under the machine">
    <dl v-if="group.cmdline || told.length" class="nb-facts">
      <template v-if="group.cmdline">
        <dt>Extra kernel options</dt>
        <dd>
          <code>{{ group.cmdline }}</code>
        </dd>
      </template>
      <template v-for="[name, value] in told" :key="name">
        <dt>
          <code>{{ name }}</code>
        </dt>
        <dd>{{ value }}</dd>
      </template>
    </dl>
    <p v-else class="text-body-secondary">Nothing.</p>
  </BaseTile>
</template>

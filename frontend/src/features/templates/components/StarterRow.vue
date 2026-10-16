<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import BaseRow from "@/components/BaseRow.vue";
import SheetPicture from "@/components/SheetPicture.vue";
import type { Starter } from "@/features/templates/api";
import { pageOf } from "@/utils/pages";

// A starter file: whether it is here as it came, and otherwise what can be done about that. What somebody has changed in
// it only goes once they have said so twice.
defineProps<{ starter: Starter; busy: boolean }>();
const emit = defineEmits<{ replace: []; back: [] }>();

const asks = ref(false);
const button = useTemplateRef("button"); // that is there in place of the one that was pressed
async function ask(now: boolean): Promise<void> {
  asks.value = now;
  await nextTick();
  button.value?.focus();
}
</script>

<template>
  <BaseRow :name="starter.name" :under="starter.state !== 'here'">
    <template #picture><SheetPicture :system="starter.system" size="sm" /></template>
    {{ starter.comment }}
    <template #end>
      <BaseChip v-if="starter.state === 'here'" tone="success" icon="check-lg">Here</BaseChip>
      <template v-else-if="starter.state === 'gone'">
        <span>Deleted</span>
        <button type="button" class="btn btn-sm btn-soft" :disabled="busy" @click="emit('back')">Put it back</button>
      </template>
      <template v-else-if="starter.state === 'kept_out'">
        <span>One of yours has its name</span>
        <RouterLink class="btn btn-sm btn-soft" :to="pageOf('template', { id: starter.id!, name: starter.name })">
          Open that
        </RouterLink>
      </template>
      <template v-else-if="asks">
        <span class="text-danger-emphasis fw-semibold">What you changed goes</span>
        <button type="button" class="btn btn-sm btn-danger" :disabled="busy" @click="emit('replace')">Replace</button>
        <button ref="button" type="button" class="btn btn-sm btn-soft" :disabled="busy" @click="ask(false)">
          Keep mine
        </button>
      </template>
      <template v-else>
        <span>Changed here</span>
        <button ref="button" type="button" class="btn btn-sm btn-soft" @click="ask(true)">Use the starter…</button>
      </template>
    </template>
  </BaseRow>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { Machine } from "@/api/types";
import { useAtOnce } from "@/features/machines/composables/useAtOnce";
import type { Deed } from "@/utils/machines";

// What there is to do about a machine (utils/machines.ts): this leads to where that is done, or does it at once.
defineProps<{ machine: Machine; deed: Deed }>();
const emit = defineEmits<{ changed: [] }>();

const { ask, busy } = useAtOnce(() => emit("changed"));
</script>

<template>
  <RouterLink v-if="deed.to" class="btn btn-primary" :to="deed.to">{{ deed.words }}</RouterLink>
  <button
    v-else-if="deed.does"
    type="button"
    class="btn"
    :class="deed.does === 'own_disk' ? 'btn-tile' : 'btn-primary'"
    :disabled="busy"
    @click="ask(machine, deed.does)"
  >
    {{ deed.words }}
  </button>
</template>

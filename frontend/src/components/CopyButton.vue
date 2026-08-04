<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useCopy } from "@/composables/useCopy";

// Copies something, and says for a moment that it has. Beside a field it is round, and elsewhere it has its name on it.
// While there is nothing to copy, it cannot be pressed.
defineProps<{ value: string; named?: boolean; small?: boolean }>();
const { copy, copied } = useCopy();
</script>

<template>
  <button
    type="button"
    class="btn btn-soft"
    :class="{ 'btn-round': !named, 'btn-sm': small }"
    :aria-label="named ? undefined : 'Copy'"
    :title="named ? undefined : 'Copy'"
    :disabled="!value"
    @click="copy(value)"
  >
    <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i
    ><template v-if="named">Copy</template>
  </button>
  <span class="visually-hidden" role="status">{{ copied ? "Copied." : "" }}</span>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseLabelled from "@/components/BaseLabelled.vue";
import { useCopy } from "@/composables/useCopy";

// Something to take along, with a button that copies it.
defineProps<{ label: string; value: string; help?: string }>();
const { copy, copied } = useCopy();
</script>

<template>
  <BaseLabelled v-slot="{ id, more }" :label="label" :help="help">
    <div class="nb-copy">
      <input
        :id="id"
        class="form-control nb-mono"
        :value="value"
        readonly
        :aria-describedby="more"
        @focus="($event.target as HTMLInputElement).select()"
      />
      <button type="button" class="btn btn-soft btn-round" aria-label="Copy" title="Copy" @click="copy(value)">
        <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
      </button>
      <span class="visually-hidden" role="status">{{ copied ? "Copied." : "" }}</span>
    </div>
  </BaseLabelled>
</template>

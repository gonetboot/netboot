<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";

// Something that is on or off, with what it means beneath, or which variable sets it where the server starts (fixed).
defineProps<{ label: string; about?: string; fixed?: string }>();
const on = defineModel<boolean>({ required: true });
const id = useId();
</script>

<template>
  <div class="form-check form-switch">
    <input :id="id" v-model="on" type="checkbox" role="switch" class="form-check-input" :disabled="!!fixed" />
    <label class="form-check-label" :for="id">
      {{ label
      }}<small v-if="fixed"
        >Set by <code>{{ fixed }}</code> where this server starts.</small
      ><small v-else-if="about">{{ about }}</small>
    </label>
  </div>
</template>

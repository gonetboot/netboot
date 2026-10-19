<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";

// Something that is on or off, with what it means beneath.
defineProps<{ label: string; about?: string }>();
const on = defineModel<boolean>({ required: true });
const id = useId();
</script>

<template>
  <div class="form-check form-switch">
    <input :id="id" v-model="on" type="checkbox" role="switch" class="form-check-input" />
    <label class="form-check-label" :for="id">
      {{ label }}<small v-if="about">{{ about }}</small>
    </label>
  </div>
</template>

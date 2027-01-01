<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";

// Something that is so or not, with what it means beneath.
defineProps<{ label: string; about?: string }>();
const on = defineModel<boolean>({ required: true });
const id = useId();
</script>

<template>
  <div class="form-check">
    <input :id="id" v-model="on" type="checkbox" class="form-check-input" />
    <label class="form-check-label" :for="id">
      {{ label }}<small v-if="about">{{ about }}</small>
    </label>
  </div>
</template>

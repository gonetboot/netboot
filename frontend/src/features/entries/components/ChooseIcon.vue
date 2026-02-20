<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseWindow from "@/components/BaseWindow.vue";
import IconChoice from "@/features/entries/components/IconChoice.vue";

// Another icon for an entry, which is saved with whatever else is changed on its page.
const icon = defineModel<string>({ required: true });
defineEmits<{ close: [] }>();
</script>

<template>
  <BaseWindow class="nb-window-md" title="Choose another icon" @close="$emit('close')">
    <IconChoice v-model="icon" bare />
    <template #foot>
      <button type="button" class="btn btn-primary" @click="$emit('close')">Done</button>
    </template>
  </BaseWindow>
</template>

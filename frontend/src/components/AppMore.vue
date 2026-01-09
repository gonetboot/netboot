<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseWindow from "@/components/BaseWindow.vue";
import { useThemeStore } from "@/stores/theme";

// What a phone has no room for in the dock.
defineEmits<{ close: [] }>();

const theme = useThemeStore();
</script>

<template>
  <BaseWindow title="More" @close="$emit('close')">
    <template #foot>
      <button type="button" class="btn btn-soft" @click="theme.flip()">
        <i class="bi bi-circle-half" aria-hidden="true"></i>Light or dark
      </button>
    </template>
  </BaseWindow>
</template>

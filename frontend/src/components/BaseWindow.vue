<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";

import BaseDialog from "@/components/BaseDialog.vue";
import WindowHead from "@/components/WindowHead.vue";

// A window with a title, what it is about, and buttons at its foot. One that asks is an AskWindow, and one that makes
// something a MakeWindow.
defineProps<{ title: string; lead?: string; stay?: boolean }>();
const emit = defineEmits<{ close: [] }>();

const titleId = useId();
</script>

<template>
  <BaseDialog :labelledby="titleId" :stay="stay" @close="emit('close')">
    <div class="nb-window-in">
      <WindowHead :id="titleId" :title="title" :lead="lead" @close="emit('close')" />
      <div class="nb-window-body"><slot /></div>
      <footer v-if="$slots.foot"><slot name="foot" /></footer>
    </div>
  </BaseDialog>
</template>

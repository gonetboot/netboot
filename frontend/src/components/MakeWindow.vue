<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";

import BaseDialog from "@/components/BaseDialog.vue";
import BaseNote from "@/components/BaseNote.vue";
import WindowHead from "@/components/WindowHead.vue";

// A window that makes something, which shows at its side what will be there while it is filled in.
defineProps<{
  title: string;
  name: string; // of what is being made, and what to call it until it has one
  says?: string;
  act: string;
  off?: boolean; // there is something to put right first
  busy?: boolean;
  error?: string;
}>();
const emit = defineEmits<{ close: []; act: [] }>();

const titleId = useId();
</script>

<template>
  <BaseDialog class="nb-make" :labelledby="titleId" :stay="busy" @close="emit('close')">
    <div class="nb-look" aria-hidden="true">
      <slot name="picture" />
      <div>
        <b>{{ name }}</b>
        <p>{{ says }}</p>
      </div>
    </div>
    <form class="nb-window-in" novalidate @submit.prevent="emit('act')">
      <WindowHead :id="titleId" :title="title" @close="emit('close')" />
      <div class="nb-form">
        <BaseNote v-if="error" tone="danger" role="alert">{{ error }}</BaseNote>
        <slot />
      </div>
      <footer>
        <button type="button" class="btn btn-soft" :disabled="busy" @click="emit('close')">Cancel</button>
        <button type="submit" class="btn btn-primary" :disabled="off || busy">{{ act }}</button>
      </footer>
    </form>
  </BaseDialog>
</template>

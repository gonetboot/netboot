<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useTemplateRef, watch } from "vue";

import { useToastsStore } from "@/stores/toasts";

// What is said for a moment, at the foot of the page. A window would cover it, so it is a popover, which stands over
// everything that was there when it opened, and it opens again for each thing there is to say.
const toasts = useToastsStore();
const box = useTemplateRef<HTMLElement>("box");

watch(
  () => toasts.items.length,
  (now, before) => {
    if (now <= before) return;
    box.value?.hidePopover?.();
    box.value?.showPopover?.();
  },
  { flush: "post" },
);
</script>

<template>
  <div ref="box" class="toast-container position-fixed" popover="manual" aria-live="polite">
    <div v-for="toast in toasts.items" :key="toast.id" class="toast show" :role="toast.bad ? 'alert' : 'status'">
      <span class="nb-disc" :class="toast.bad ? 'nb-disc-bad' : 'nb-disc-ok'" aria-hidden="true">
        <i class="bi" :class="toast.bad ? 'bi-exclamation-lg' : 'bi-check-lg'"></i>
      </span>
      <div>
        {{ toast.words }}<small v-if="toast.more">{{ toast.more }}</small>
      </div>
      <button v-if="toast.bad" type="button" class="nb-close" aria-label="Close" @click="toasts.dismiss(toast.id)">
        <i class="bi bi-x-lg" aria-hidden="true"></i>
      </button>
    </div>
  </div>
</template>

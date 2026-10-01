<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId, useTemplateRef, watch } from "vue";

import BaseDialog from "@/components/BaseDialog.vue";
import BaseNote from "@/components/BaseNote.vue";
import WindowHead from "@/components/WindowHead.vue";

// A window that makes something, which shows at its side what will be there while it is filled in. Where Cancel does more than
// to close it, there is another button for that (cancel).
const props = defineProps<{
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

// Its button is at the end, and a browser takes the keyboard away from it meanwhile. What is wrong may be out of sight
// from there, so that is where the keyboard goes.
const form = useTemplateRef<HTMLFormElement>("form");
watch(
  () => props.busy,
  (busy) => busy || form.value?.querySelector<HTMLElement>("[role=alert], [aria-invalid=true]")?.focus(),
  { flush: "post" },
);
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
    <form ref="form" class="nb-window-in" novalidate @submit.prevent="emit('act')">
      <WindowHead :id="titleId" :title="title" @close="emit('close')" />
      <div class="nb-window-body nb-form">
        <BaseNote v-if="error" tone="danger" role="alert" tabindex="-1">{{ error }}</BaseNote>
        <slot />
      </div>
      <footer>
        <slot name="cancel">
          <button type="button" class="btn btn-soft" :disabled="busy" @click="emit('close')">Cancel</button>
        </slot>
        <button type="submit" class="btn btn-primary" :disabled="off || busy">{{ act }}</button>
      </footer>
    </form>
  </BaseDialog>
</template>

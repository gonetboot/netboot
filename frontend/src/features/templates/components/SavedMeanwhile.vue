<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseWindow from "@/components/BaseWindow.vue";
import CodeLines from "@/components/CodeLines.vue";
import type { SnippetFormat } from "@/content/formats";

// Somebody else has saved a file while it was written in here. This is what they saved, and it takes a word to write over it.
defineProps<{ name: string; body: string; paintedAs: SnippetFormat }>();
const emit = defineEmits<{ close: []; theirs: []; mine: [] }>();
</script>

<template>
  <BaseWindow
    class="nb-window-lg"
    title="Somebody else has saved it meanwhile"
    :lead="`This is what is saved of ${name} now. Nothing of what you wrote is lost: it is still in the file behind this window.`"
    @close="emit('close')"
  >
    <CodeLines :text="body" :format="paintedAs" label="What is saved now" />
    <template #foot>
      <button type="button" class="btn btn-soft" @click="emit('close')">Go on writing</button>
      <button type="button" class="btn btn-soft" @click="emit('theirs')">Take theirs</button>
      <button type="button" class="btn btn-danger" @click="emit('mine')">Save mine over it</button>
    </template>
  </BaseWindow>
</template>

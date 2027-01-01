<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref } from "vue";

import type { Named } from "@/api/types";
import BaseField from "@/components/BaseField.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import { useAction } from "@/composables/useAction";
import { addFile, type Kind } from "@/features/templates/api";
import FilePicture from "@/features/templates/components/FilePicture.vue";
import type { Written } from "@/features/templates/composables/useWriting";
import { useToastsStore } from "@/stores/toasts";

// Keeps what is in the editor as another file. The one that it comes from stays as it is saved.
const props = defineProps<{ kind: Kind; system?: string; written: Written; changed: boolean }>();
const emit = defineEmits<{ close: []; added: [file: Named] }>();

const toasts = useToastsStore();
const name = ref(`${props.written.name}-copy`);

const { run, busy, error, fields } = useAction(async () => {
  const file = await addFile(props.kind, { ...props.written, name: name.value });
  toasts.done(`${file.name} is added.`);
  emit("added", file);
});
</script>

<template>
  <MakeWindow
    title="Make a copy"
    :name="name || 'A copy'"
    :says="
      changed ? 'With what you changed. The other file stays as it is saved.' : 'The same file under another name.'
    "
    act="Make a copy"
    :busy="busy"
    :error="fields.name ? undefined : error"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><FilePicture :kind="kind" :system="system" size="xl" /></template>
    <BaseField v-model="name" label="Name" autofocus :wrong="fields.name" />
  </MakeWindow>
</template>

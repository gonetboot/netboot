<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRouter } from "vue-router";

import BaseField from "@/components/BaseField.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import PictureChoice from "@/components/PictureChoice.vue";
import SheetPicture from "@/components/SheetPicture.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { FORMATS, type Format } from "@/content/formats";
import { addFile, getFormat, type Values } from "@/features/templates/api";
import FormatField from "@/features/templates/components/FormatField.vue";
import { useToastsStore } from "@/stores/toasts";
import { pageOf } from "@/utils/pages";

// Writes an answer file that installs as it is, made from a few choices, and opens it.
const emit = defineEmits<{ close: [] }>();

const router = useRouter();
const toasts = useToastsStore();

const name = ref("");
const format = ref<Format>("preseed");
const readers = (Object.keys(FORMATS) as Format[]).map((value) => ({
  value,
  name: FORMATS[value].offered,
  says: value === "other" ? "Plain text" : FORMATS[value].name,
}));

const known = useLoad(() => getFormat(format.value));
watch(format, known.load, { immediate: true });
const choices = computed(() => (known.data.value?.id === format.value ? known.data.value.choices : []));
const values = ref<Values>({});
watch(choices, (now) => (values.value = Object.fromEntries(now.map((field) => [field.name, field.default]))));

const { run, busy, error, fields } = useAction(async () => {
  const template = await addFile("template", { name: name.value, format: format.value, choices: values.value });
  toasts.done(`${template.name} is written.`, "No machine is sent it until a boot entry uses it.");
  await router.push(pageOf("template", template));
});
const elsewhere = computed(() => (Object.keys(fields.value).length ? undefined : error.value || known.error.value));
</script>

<template>
  <MakeWindow
    class="nb-make-wide"
    title="Add a template"
    :name="name || 'A new template'"
    :says="FORMATS[format].begins"
    act="Write it"
    :busy="busy"
    :error="elsewhere"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><SheetPicture :system="FORMATS[format].system" size="xl" /></template>
    <BaseField v-model="name" label="Name" autofocus :wrong="fields.name" />
    <PictureChoice
      v-slot="{ choice }"
      v-model="format"
      label="Whose installer reads it"
      :choices="readers"
      :wrong="fields.format"
    >
      <SystemPicture :system="FORMATS[choice.value].system" />
    </PictureChoice>
    <div v-if="choices.length" class="nb-soft nb-form nb-form-two">
      <FormatField
        v-for="field in choices"
        :key="field.name"
        v-model="values[field.name]!"
        :field="field"
        :wrong="fields[field.name]"
      />
    </div>
  </MakeWindow>
</template>

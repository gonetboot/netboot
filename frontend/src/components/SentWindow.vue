<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";

import type { Named, Sent } from "@/api/types";
import BaseNote from "@/components/BaseNote.vue";
import BaseSegments from "@/components/BaseSegments.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import CodeLines from "@/components/CodeLines.vue";
import CopyButton from "@/components/CopyButton.vue";
import { useLoad } from "@/composables/useLoad";

// What a machine would be sent if it booted now: its boot script, and what answers its installer. For something that
// several machines boot it is written for one of them, or for one that is made up, whose number is 0.
const props = defineProps<{
  title: string;
  read: (machine: number) => Promise<Sent>;
  machines?: Named[];
}>();
const emit = defineEmits<{ close: [] }>();

const machine = ref(props.machines?.[0]?.id ?? 0);
const sent = useLoad(async () => {
  const whose = machine.value;
  return { ...(await props.read(whose)), whose };
});
const opens = ref(false);
onMounted(async () => {
  await sent.load();
  opens.value = !!sent.data.value || !!sent.error.value;
  if (!opens.value) emit("close"); // the frame says that Netboot does not answer
});

// Once another machine is picked, what is there is not for that one. It only keeps the place, out of sight.
const waits = computed(() => sent.data.value?.whose !== machine.value);
watch(machine, () => {
  sent.error.value = "";
  void sent.load();
});

type Which = keyof Sent;
const which = ref<Which>("script");
const files: { value: Which; name: string }[] = [
  { value: "script", name: "Boot script" },
  { value: "answers", name: "Answer file" },
];
const file = computed(() => (sent.error.value ? null : sent.data.value?.[which.value]));
const lead = computed(() => {
  const whose = props.machines ? "the machine’s" : "this machine’s";
  if (which.value === "answers")
    return `Its installer’s questions, answered. This is the file with ${whose} own values in it.`;
  return props.machines
    ? `The boot script, with ${whose} own values in it.`
    : "The first thing it asks for: a short script that says what to load.";
});
</script>

<template>
  <!-- It opens once there is something to read, or it would grow under the eyes of whoever opened it. -->
  <BaseWindow v-if="opens" class="nb-window-lg" :title="title" :lead="lead" @close="$emit('close')">
    <div class="nb-sent">
      <BaseSegments v-if="sent.data.value?.answers" v-model="which" label="Which file" :segments="files" />
      <select v-if="machines" v-model="machine" class="form-select" aria-label="Written for">
        <option :value="0">Written for an example machine</option>
        <option v-for="one in machines" :key="one.id" :value="one.id">Written for {{ one.name }}</option>
      </select>
      <CopyButton v-if="file?.text" named :value="waits ? '' : file.text" />
    </div>
    <BaseNote v-if="sent.error.value" tone="danger" role="alert">{{ sent.error.value }}</BaseNote>
    <p v-else-if="waits" class="nb-beside-say nb-ghosts position-absolute" role="status">Filling it in</p>
    <BaseNote v-if="file?.error" :class="{ invisible: waits }" tone="warning">
      {{ file.error }} A machine is sent to its own disk until that is put right.
    </BaseNote>
    <CodeLines
      v-else-if="file"
      :class="{ invisible: waits }"
      :text="file.text"
      :label="which === 'script' ? 'Boot script' : 'Answer file'"
      :wrap="which === 'script'"
    />
  </BaseWindow>
</template>

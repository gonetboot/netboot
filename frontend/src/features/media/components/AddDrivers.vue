<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import { useAction } from "@/composables/useAction";
import { addDrivers, type LeftOut } from "@/features/media/api";
import { useDrop } from "@/features/media/drop";
import { useToastsStore } from "@/stores/toasts";
import { amount } from "@/utils/bytes";
import { count } from "@/utils/words";

// Sends drivers for Windows to the server: archives, images of discs, or the files of one.
const emit = defineEmits<{ close: []; added: [left: LeftOut[]] }>();

const toasts = useToastsStore();

const files = ref<File[]>([]);
const all = computed(() => amount(files.value.reduce((bytes, { size }) => bytes + size, 0)));
const { over, on: drops } = useDrop((...dropped) => take(dropped));
function take(chosen: File[]): void {
  if (chosen.length && !busy.value) files.value = chosen;
}

const sending = new AbortController();
const { run, busy, error } = useAction(async () => {
  const { added, left_out } = await addDrivers(files.value, sending.signal);
  toasts.done(added.length === 1 ? `${added[0]!.name} is added.` : `${added.length} drivers are added.`);
  emit("added", left_out);
});
function cancel(): void {
  sending.abort();
  emit("close");
}
</script>

<template>
  <MakeWindow
    title="Add drivers"
    name="Drivers for Windows"
    says="The Windows that is installed gets them, and so does the small one that installs it."
    act="Add them"
    :off="!files.length"
    :busy="busy"
    :error="error"
    v-on="drops"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><BasePicture icon="pci-card-network" size="xl" /></template>
    <label class="nb-drop" :class="{ 'nb-drop-over': over }">
      <i class="bi" :class="files.length ? 'bi-file-earmark-zip' : 'bi-cloud-upload'" aria-hidden="true"></i>
      <template v-if="files.length">
        <b>{{ files.length === 1 ? files[0]!.name : count(files.length, "file") }}</b>
        <span v-if="busy" role="status">{{ all }} on the way. It is over once this window closes.</span>
        <span v-else>{{ all }}, or <span class="nb-link">choose something else</span></span>
      </template>
      <template v-else>
        <b>Drop a ZIP or an ISO here</b>
        <span>or <span class="nb-link">choose it on this computer</span></span>
      </template>
      <input
        type="file"
        multiple
        :disabled="busy"
        @change="take([...(($event.target as HTMLInputElement).files ?? [])])"
      />
    </label>
    <p class="form-text">
      All drivers in it are found, for each Windows the right ones. The files of a single driver will do as well: the
      one that ends in .inf, and those beside it. What comes as a setup program has to be unpacked first.
    </p>
    <template v-if="busy" #cancel>
      <button type="button" class="btn btn-soft" @click="cancel">Cancel</button>
    </template>
  </MakeWindow>
</template>

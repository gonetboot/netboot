<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import { useAction } from "@/composables/useAction";
import { addBootloaders, type Bootloaders } from "@/features/media/api";
import { lackingLoaders } from "@/features/media/words";
import { useToastsStore } from "@/stores/toasts";
import { listed } from "@/utils/words";

// The bootloaders, which every machine starts from. When some of them are missing, somebody has to get them.
const props = defineProps<{ loaders: Bootloaders; may?: boolean }>();
const emit = defineEmits<{ changed: [] }>();

const toasts = useToastsStore();

const lacking = computed(() => lackingLoaders(props.loaders));
const first = computed(() => props.loaders.files.filter(({ windows }) => !windows));
const onlyWindows = computed(() => first.value.every(({ here }) => here));
const coming = computed(() => props.loaders.last?.state === "coming");
const failed = computed(() => (props.loaders.last?.state === "failed" ? props.loaders.last.reason : ""));
const them = computed(() => (props.loaders.files.filter(({ here }) => !here).length === 1 ? "it" : "them"));

const { run, busy, error } = useAction(async () => {
  await addBootloaders();
  emit("changed");
});
async function get(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("The bootloaders could not be got.", error.value);
}
</script>

<template>
  <BaseTile v-if="lacking" class="nb-need">
    <h2>{{ lacking }}</h2>
    <p>
      {{
        onlyWindows
          ? "It is what starts Windows PE on a machine, and every Windows is installed from that."
          : "Every machine loads one of these first, whatever it boots after."
      }}
      <template v-if="coming">{{ them === "it" ? "It is on its way." : "They are on their way." }}</template>
      <template v-else-if="failed">Getting {{ them }} did not work: {{ failed }}</template>
      <template v-else>
        {{ them === "it" ? "It is" : "They are" }} fetched from {{ listed(loaders.hosts) }}, which takes a few seconds.
      </template>
    </p>
    <div v-if="may" class="nb-acts">
      <button type="button" class="btn btn-sm btn-primary" :disabled="busy || coming" @click="get">
        {{ failed ? "Try again" : `Get ${them}` }}
      </button>
    </div>
  </BaseTile>
  <BaseTile v-else>
    <ul class="nb-rows nb-rows-tight">
      <BaseRow name="Bootloaders" under>
        <template #picture><BasePicture icon="lightning-charge" size="sm" /></template>
        All {{ first.length }} are here. Every machine loads one of these first, whatever it boots after
        <template v-if="failed">. Getting them again did not work: {{ failed }}</template>
        <template v-if="may && !coming" #end>
          <button type="button" class="btn btn-sm btn-soft" :disabled="busy" @click="get">Get them again</button>
        </template>
      </BaseRow>
    </ul>
  </BaseTile>
</template>

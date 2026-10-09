<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getAnswerFiles, getEntries } from "@/features/entries/api";
import { getFleet, getMachine } from "@/features/machines/api";
import MachineEdit from "@/features/machines/components/MachineEdit.vue";
import { getNetworks } from "@/features/networks/api";

const props = defineProps<{ id: string }>();

// Everything comes at once, so that no field is moved by what comes after it. What other machines have already is among it.
const entries = useLoad(getEntries);
const files = useLoad(getAnswerFiles);
const page = useLoad(async () => {
  const [machine, fleet, networks] = await Promise.all([
    getMachine(props.id),
    getFleet(),
    getNetworks(),
    entries.load(),
    files.load(),
  ]);
  return { machine, fleet, networks };
});
onMounted(page.load);
useKeepUp(page.load, 10);

const name = computed(() => page.data.value?.machine.name);
usePageTitle(computed(() => (name.value ? `Edit ${name.value}` : "")));
</script>

<template>
  <PageBack :to="{ name: 'machine', params: { id } }">{{ name ?? "Machine" }}</PageBack>
  <BaseLoaded v-slot="{ data }" :of="page" what="the machine">
    <MachineEdit :of="data" :entries="entries" :files="files" @changed="page.load" />
  </BaseLoaded>
</template>

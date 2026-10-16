<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, watch } from "vue";
import { useRouter } from "vue-router";

import { useLoad } from "@/composables/useLoad";
import { getEntries } from "@/features/entries/api";
import { stillToSay } from "@/features/machines/adding";
import { getFleet, type Added, type MachineInFull } from "@/features/machines/api";
import AddMachine from "@/features/machines/components/AddMachine.vue";
import { getNetworks } from "@/features/networks/api";
import { useToastsStore } from "@/stores/toasts";
import { pageOf } from "@/utils/pages";

// Makes a machine like another one, and goes on to it: to where the rest is said that only somebody at the machine knows, if
// there is any.
const props = defineProps<{ machine: MachineInFull }>();
const emit = defineEmits<{ close: [] }>();

const router = useRouter();
const toasts = useToastsStore();

const fleet = useLoad(getFleet);
const networks = useLoad(getNetworks);
const entries = useLoad(getEntries);
onMounted(() => Promise.all([fleet.load(), networks.load(), entries.load()]));
watch(fleet.error, (why) => {
  toasts.failed("That did not work.", why);
  emit("close");
});

const go = (copy: Added): void =>
  void router.push(pageOf(stillToSay(props.machine) ? "machine-edit" : "machine", copy));
</script>

<template>
  <AddMachine
    v-if="fleet.data.value"
    :fleet="fleet.data.value"
    :networks="networks"
    :entries="entries"
    :like="machine"
    @close="emit('close')"
    @added="go"
  />
</template>

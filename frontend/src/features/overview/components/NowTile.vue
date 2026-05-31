<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import MachineApp from "@/components/MachineApp.vue";
import type { Some } from "@/features/overview/api";
import MachineApps from "@/features/overview/components/MachineApps.vue";
import { count } from "@/utils/words";

// The machines that install now. A few of them are large, so that one sees how far each has come from across the room.
const props = defineProps<{ installing: Some; machines: number }>();

const few = computed(() => props.installing.count <= 4);
</script>

<template>
  <BaseTile
    class="nb-now"
    title="Installing now"
    :note="`${installing.count.toLocaleString('en-US')} of ${count(machines, 'machine')}`"
  >
    <div v-if="few" class="nb-now-row">
      <MachineApp
        v-for="machine in installing.machines"
        :key="machine.id"
        :machine="machine"
        size="xl"
        :word="machine.state === 'booting' ? 'Just booted' : undefined"
      />
    </div>
    <MachineApps v-else :some="installing" :rest="{ name: 'machines', query: { show: 'installing' } }" />
  </BaseTile>
</template>

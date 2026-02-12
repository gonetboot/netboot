<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Machine, NetworkSettings } from "@/api/types";
import BaseApp from "@/components/BaseApp.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import MachineApp from "@/components/MachineApp.vue";

// Why a network stays: machines have an address on it. These are some of them, and how many more there are.
const props = defineProps<{ network: NetworkSettings; machines: Machine[] }>();
defineEmits<{ close: [] }>();

const AT_MOST = 8;
const shown = computed(() => props.machines.slice(0, props.machines.length > AT_MOST ? AT_MOST - 1 : AT_MOST));
const more = computed(() => props.machines.length - shown.value.length);
</script>

<template>
  <BaseWindow
    class="nb-window-md"
    :title="`${network.name} can’t be deleted yet`"
    :lead="
      machines.length === 1
        ? '1 machine has an address on it. Move it to another network first, or have it take its address from DHCP.'
        : `${machines.length.toLocaleString('en-US')} machines have an address on it. Move them to another network first, or have them take their address from DHCP.`
    "
    @close="$emit('close')"
  >
    <div class="nb-soft nb-apps nb-apps-four">
      <MachineApp v-for="machine in shown" :key="machine.id" :machine="machine" bare />
      <BaseApp v-if="more" name="and more">
        <span class="nb-ico nb-ico-more">+{{ more.toLocaleString("en-US") }}</span>
      </BaseApp>
    </div>
    <template #foot>
      <button type="button" class="btn btn-primary" @click="$emit('close')">Close</button>
    </template>
  </BaseWindow>
</template>

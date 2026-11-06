<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import type { Holder } from "@/features/networks/api";
import { pageOf } from "@/utils/pages";
import { ends, when } from "@/utils/time";

// An address that is in use, and who has it. What was set aside can be freed by whoever may.
const props = defineProps<{ holder: Holder; now: Date; may: boolean }>();
defineEmits<{ free: [] }>();

const LOOKS = {
  network: { icon: "diagram-3", words: "Network address" },
  broadcast: { icon: "broadcast", words: "Broadcast address" },
  gateway: { icon: "router", words: "Gateway" },
  name_server: { icon: "signpost-2", words: "Name server" },
  server: { icon: "hdd-network", words: "This server" },
  machine: { icon: "hdd-stack", words: "A machine" },
  lease: { icon: "plus-lg", words: "Not one of your machines" },
  aside: { icon: "slash-circle", words: "Set aside: something else answered to it" },
};
const words = computed(() => {
  const { kind, machine, hostname, mac } = props.holder;
  return [...(machine ? [machine.name] : [LOOKS[kind].words, hostname]), mac].filter(Boolean).join(", ");
});
const until = computed(() => {
  if (!props.holder.until) return "";
  const over = new Date(props.holder.until);
  return props.holder.kind === "lease" ? `Lease ends ${ends(over, props.now)}` : `Until ${when(over, props.now, true)}`;
});
</script>

<template>
  <BaseRow
    :name="holder.address"
    :to="holder.machine ? pageOf('machine', holder.machine) : undefined"
    :under="until !== ''"
  >
    <template #picture>
      <MachinePicture v-if="holder.machine" :machine="holder.machine" size="sm" />
      <BasePicture v-else :icon="LOOKS[holder.kind].icon" :none="holder.kind === 'lease'" size="sm" />
    </template>
    {{ words }}
    <template v-if="until" #end>
      <span>{{ until }}</span>
      <button v-if="holder.kind === 'aside' && may" type="button" class="btn btn-sm btn-soft" @click="$emit('free')">
        Free it<span class="visually-hidden">: {{ holder.address }}</span>
      </button>
    </template>
  </BaseRow>
</template>

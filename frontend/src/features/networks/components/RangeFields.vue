<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch, type WritableComputedRef } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseSwitch from "@/components/BaseSwitch.vue";
import { suggested, type Range } from "@/features/networks/draft";

// Whether addresses are given out on a network, and which.
const props = defineProps<{ about: string; subnet: string; wrong: Readonly<Record<string, string>> }>();
const range = defineModel<Range | null>({ required: true });

// With the switch comes a range to begin with, which goes along while the network is being written. One that somebody
// wrote stays as it is, and is there again when it is switched off and on.
let offered: Range = { from: "", to: "" };
let written: Range | undefined;
const isWritten = ({ from, to }: Range): boolean => !!(from || to) && !(from === offered.from && to === offered.to);

function offer(): void {
  offered = suggested(props.subnet) ?? offered;
  range.value = offered;
}
const on = computed({
  get: () => range.value !== null,
  set(on) {
    if (range.value && isWritten(range.value)) written = range.value;
    if (!on) range.value = null;
    else if (written) range.value = written;
    else offer();
  },
});
watch(
  () => props.subnet,
  () => {
    if (range.value && !isWritten(range.value)) offer();
  },
);

const end = (which: keyof Range): WritableComputedRef<string> =>
  computed({
    get: () => range.value?.[which] ?? "",
    set: (address) => (range.value = { from: "", to: "", ...range.value, [which]: address }),
  });
const from = end("from");
const to = end("to");
</script>

<template>
  <div class="nb-form grid">
    <BaseSwitch v-model="on" class="g-col-12" label="Netboot gives out addresses here" :about="about" />
    <template v-if="on">
      <BaseField v-model="from" class="g-col-6" label="From" :wrong="wrong.range_from" />
      <BaseField v-model="to" class="g-col-6" label="To" :wrong="wrong.range_to" />
    </template>
  </div>
</template>

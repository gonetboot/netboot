<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import AddressMap, { type Mapped } from "@/components/AddressMap.vue";
import BaseField from "@/components/BaseField.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import { useAction } from "@/composables/useAction";
import { addNetwork } from "@/features/networks/api";
import RangeFields from "@/features/networks/components/RangeFields.vue";
import { requestOf, type NetworkDraft } from "@/features/networks/draft";
import { useToastsStore } from "@/stores/toasts";
import { between, blockOf, holds, lastOf } from "@/utils/addresses";
import { count } from "@/utils/words";

const emit = defineEmits<{ close: []; added: [] }>();

const toasts = useToastsStore();

type Asked = Pick<NetworkDraft, "name" | "subnet" | "gateway" | "name_servers" | "range">;
const draft = ref<Asked>({ name: "", subnet: "", gateway: "", name_servers: "", range: null });

const { run, busy, error, fields } = useAction(async () => {
  const network = await addNetwork(requestOf(draft.value));
  toasts.done(`${network.name} is added.`, "It has a map of its own on this page.");
  emit("added");
  emit("close");
});

// ---- what it will be, as far as it is written

const mapped = computed((): Mapped => {
  const { name, subnet, gateway, range } = draft.value;
  return {
    name,
    subnet,
    range_from: range?.from ?? "",
    range_to: range?.to ?? "",
    addresses: [{ address: gateway, kind: "gateway", machine_id: null }],
  };
});
const says = computed(() => {
  const network = blockOf(draft.value.subnet);
  if (!network) return "Its addresses are drawn here as you write them.";
  const range = between(mapped.value.range_from, mapped.value.range_to);
  const inIt = range && holds(network, range.first) && holds(network, lastOf(range));
  const all = count(network.size - 2, "address", "addresses"); // the first and the last are nobody's
  return inIt ? `${all}, ${range.size.toLocaleString("en-US")} of them to give out.` : `${all}.`;
});
</script>

<template>
  <MakeWindow
    class="nb-make-md"
    title="Add a network"
    :name="draft.name || 'A new network'"
    :says="says"
    act="Add network"
    :busy="busy"
    :error="Object.keys(fields).length ? '' : error"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><AddressMap :of="mapped" size="sm" still /></template>
    <div class="nb-form grid">
      <BaseField
        v-model="draft.name"
        class="g-col-12 g-col-sm-6"
        label="Name"
        autocapitalize="words"
        autofocus
        :wrong="fields.name"
      />
      <BaseField
        v-model="draft.subnet"
        class="g-col-12 g-col-sm-6"
        label="Addresses"
        placeholder="10.20.0.0/24"
        help="The whole of it, written with its size."
        :wrong="fields.subnet"
      />
      <BaseField v-model="draft.gateway" class="g-col-12 g-col-sm-6" label="Gateway" :wrong="fields.gateway" />
      <BaseField
        v-model="draft.name_servers"
        class="g-col-12 g-col-sm-6"
        label="Name servers"
        :wrong="fields.name_servers"
      />
    </div>
    <RangeFields
      v-model="draft.range"
      about="Only while its own DHCP server is on. Otherwise your DHCP server does this."
      :subnet="draft.subnet"
      :wrong="fields"
    />
  </MakeWindow>
</template>

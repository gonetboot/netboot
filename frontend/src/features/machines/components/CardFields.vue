<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";

import type { Network } from "@/api/types";
import BaseField from "@/components/BaseField.vue";
import BaseTile from "@/components/BaseTile.vue";
import SelectField from "@/components/SelectField.vue";
import type { Listed } from "@/features/machines/api";
import MacField from "@/features/machines/components/MacField.vue";
import { useFree } from "@/features/machines/composables/useFree";
import { takesNext, type CardDraft, type How } from "@/features/machines/draft";
import { addressTaken, holding, usualFor } from "@/features/machines/taken";
import { numberOf } from "@/utils/addresses";

// One of the interfaces of a machine. What it takes from its network stands in its empty fields.
const props = defineProps<{
  title: string;
  machines: Listed[]; // all of them, and which of them this is (me)
  me: number;
  group: number; // 0 for none. A new address is looked for beside theirs.
  networks: Network[];
  ahead: number; // how many others of this machine are given the next free one there before it
  several: boolean;
  called: string; // what the machine calls itself, for its primary one
  wrong: Readonly<Record<string, string>>;
}>();
const emit = defineEmits<{ primary: []; remove: [] }>();
const card = defineModel<CardDraft>({ required: true });

const id = useId();
const name = useTemplateRef("name");
defineExpose({ focus: () => name.value?.focus() });

// ---- its address

const HOWS: { value: How; name: string }[] = [
  { value: "dhcp", name: "From DHCP" },
  { value: "reserved", name: "Reserved on DHCP" },
  { value: "fixed", name: "Fixed" },
];

// What DHCP gives it is not set here. An address that it had of its own is there again when it is to have one again.
let had: Pick<CardDraft, "network" | "address"> | undefined;
const how = computed({
  get: () => card.value.how,
  set(now) {
    const { how: before, network, address, gateway } = card.value;
    card.value.how = now;
    if (now === "dhcp") {
      had = { network, address };
      keepsGateway.value = gateway !== "";
      Object.assign(card.value, { network: 0, address: "" });
    } else if (before === "dhcp") {
      const usual = usualFor(props.group, props.networks, props.machines)?.id ?? 0;
      Object.assign(card.value, had ?? { network: usual, address: "" });
    }
  },
});
// Hardly any needs another gateway than DHCP says. One that is set is not out of sight.
const keepsGateway = ref(card.value.gateway !== "");

const on = computed(() => props.networks.find(({ id }) => id === card.value.network));
const networks = computed(() => [
  { value: 0, name: "None" },
  ...props.networks.map(({ id, name }) => ({ value: id, name })),
]);
// An address is on one network, so the two go together. What was written for one is there again when that is picked again.
const written = new Map<number, string>();
const network = computed({
  get: () => card.value.network,
  set(now) {
    written.set(card.value.network, card.value.address);
    Object.assign(card.value, { network: now, address: written.get(now) ?? "" });
  },
});
const address = computed({
  get: () => card.value.address,
  set(typed) {
    card.value.address = typed;
    if (!Number.isNaN(numberOf(typed))) card.value.network = holding(typed, props.networks)?.id ?? 0;
  },
});

const taken = computed(() => addressTaken(card.value.address, on.value, props.machines, props.me));
const free = useFree(() => {
  if (!on.value) return undefined;
  if (taken.value) return { on: on.value.id, after: card.value.address.trim() };
  return takesNext(card.value) ? { on: on.value.id, group_id: props.group, count: props.ahead + 1 } : undefined;
});
const next = computed(() => free.value?.[taken.value ? 0 : props.ahead]);
const wrongAddress = computed(() => {
  if (taken.value) return next.value ? `${taken.value} The next free one is ${next.value}.` : taken.value;
  if (free.value && !next.value) return `${on.value!.name} has no address left that is free.`;
  return props.wrong.address;
});

// ---- what few machines need. It is opened by whoever wants it, or because some of it is set, and stays open.

const RARE = ["dns_name", "vlan", "mtu", "ipv6_address", "ipv6_prefix", "ipv6_gateway"] as const;
const open = ref(false);
watch(
  () => RARE.some((field) => card.value[field] !== ""),
  (set) => (open.value ||= set),
  { immediate: true },
);
const dnsName = useTemplateRef("dnsName");
async function more(): Promise<void> {
  open.value = true;
  await nextTick();
  dnsName.value?.focus();
}
</script>

<template>
  <BaseTile :title="title">
    <template v-if="several" #end>
      <button type="button" @click="emit('remove')">Remove</button>
    </template>
    <div class="nb-form grid">
      <BaseField ref="name" v-model="card.name" class="g-col-12 g-col-sm-4" label="Name" :wrong="wrong.name" />
      <MacField v-model="card.mac" class="g-col-12 g-col-sm-4" :machines="machines" :me="me" :wrong="wrong.mac" />
      <SelectField
        v-model="how"
        class="g-col-12 g-col-sm-4"
        label="Address"
        :options="HOWS"
        :help="how === 'fixed' ? 'Netboot writes it into the installed system.' : ''"
      />
      <template v-if="how !== 'dhcp'">
        <SelectField
          v-if="props.networks.length"
          v-model="network"
          class="g-col-12 g-col-sm-4"
          label="Network"
          :options="networks"
          :wrong="wrong.next_free_on"
        />
        <BaseField
          v-model="address"
          class="g-col-12 g-col-sm-4"
          label="IP address"
          :placeholder="next"
          :help="next && !address ? 'Empty: the next free one.' : ''"
          :wrong="wrongAddress"
        />
      </template>
      <BaseField
        v-if="how !== 'dhcp' || keepsGateway"
        v-model="card.gateway"
        class="g-col-12 g-col-sm-4"
        label="Gateway"
        :placeholder="on?.gateway"
        help="Empty: the network’s own."
        :wrong="wrong.gateway"
      />
      <div v-if="several" class="form-check g-col-12">
        <input
          :id="id"
          type="radio"
          name="primary"
          class="form-check-input"
          :checked="card.primary"
          @change="emit('primary')"
        />
        <label class="form-check-label" :for="id">
          This is its primary interface<small>The one it boots over, and the one its hostname belongs to.</small>
        </label>
      </div>
      <div v-if="open" class="nb-soft g-col-12">
        <div class="nb-form grid">
          <BaseField
            ref="dnsName"
            v-model="card.dns_name"
            class="g-col-12 g-col-sm-4"
            label="DNS name"
            :placeholder="card.primary ? called : 'None'"
            :wrong="wrong.dns_name"
          />
          <BaseField
            v-model="card.vlan"
            class="g-col-12 g-col-sm-4"
            label="VLAN"
            inputmode="numeric"
            placeholder="None"
            :wrong="wrong.vlan"
          />
          <BaseField
            v-model="card.mtu"
            class="g-col-12 g-col-sm-4"
            label="MTU"
            inputmode="numeric"
            :placeholder="String(on?.mtu || 1500)"
            help="Empty: the network’s own."
            :wrong="wrong.mtu"
          />
          <BaseField
            v-model="card.ipv6_address"
            class="g-col-12 g-col-sm-6"
            label="IPv6 address"
            placeholder="None"
            :wrong="wrong.ipv6_address"
          />
          <BaseField
            v-model="card.ipv6_prefix"
            class="g-col-6 g-col-sm-3"
            label="IPv6 prefix"
            inputmode="numeric"
            placeholder="64"
            :wrong="wrong.ipv6_prefix"
          />
          <BaseField
            v-model="card.ipv6_gateway"
            class="g-col-6 g-col-sm-3"
            label="IPv6 gateway"
            placeholder="None"
            :wrong="wrong.ipv6_gateway"
          />
        </div>
      </div>
      <div v-else class="g-col-12">
        <button type="button" class="btn btn-soft btn-sm" @click="more">
          <i class="bi bi-plus-lg" aria-hidden="true"></i>DNS name, VLAN, MTU and IPv6
        </button>
      </div>
    </div>
  </BaseTile>
</template>

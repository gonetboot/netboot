<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";

import type { Network } from "@/api/types";
import BaseField from "@/components/BaseField.vue";
import SelectField from "@/components/SelectField.vue";
import type { Load } from "@/composables/useLoad";
import type { CardRequest, Listed, MachineInFull } from "@/features/machines/api";
import { useAddress } from "@/features/machines/composables/useAddress";
import { holding, usualFor } from "@/features/machines/taken";
import { some } from "@/utils/words";

// How new machines come by their addresses: DHCP gives them any, or each has the next one that is free from now on. A single
// one can have one that somebody names. What the server is to be told of that is the value, and there is none while something
// is missing.
//
// An address of their own is fixed: the installed system is told to use it. One that is only reserved here would never come to
// them from any other DHCP server.
const props = defineProps<{
  count: number; // how many of them there are
  group: number; // that they will be in, and 0 for none
  machines: Listed[]; // that there are already
  networks: Load<Network[]>;
  from?: string[]; // the addresses that they asked to boot from
  like?: MachineInFull; // what it is a copy of
  wrong?: string;
}>();
const asked = defineModel<CardRequest>();

type How = "dhcp" | "next" | "named";
const theirs = props.like?.interfaces.find(({ primary }) => primary);
const how = ref<How>(theirs?.network ? "next" : "dhcp");
const named = ref("");

const known = computed(() => props.networks.data.value ?? []);
const one = computed(() => props.count === 1);
const hows = computed(() => {
  const all: { value: How; name: string }[] = [{ value: "dhcp", name: "From DHCP" }];
  if (known.value.length || how.value === "next")
    all.push({ value: "next", name: one.value ? "The next free one" : "The next free ones" });
  if (one.value) all.push({ value: "named", name: "One I name" });
  return all;
});

// ---- on which network. Mostly something tells: the machine that this is a copy of, while both are in one group, or the rest
// of its group, or where it asked from. Otherwise somebody has to say.

const after = computed(() =>
  theirs?.network && props.group === (props.like?.group?.id ?? 0)
    ? { on: theirs.network.id, ip: theirs.address }
    : null,
);
const usual = computed(() => {
  const askedOn = new Set(props.from?.map((address) => holding(address, known.value)));
  return (
    known.value.find(({ id }) => id === after.value?.on) ??
    usualFor(props.group, known.value, props.machines) ??
    (askedOn.size === 1 ? [...askedOn][0] : undefined)
  );
});
const picked = ref(0);
const on = computed(() => usual.value ?? known.value.find(({ id }) => id === picked.value) ?? known.value[0]);
const network = computed({ get: () => on.value!.id, set: (id) => (picked.value = id) }); // where there are some

// ---- which address

const next = computed(() => ({
  count: props.count,
  ...(after.value ? { after: after.value.ip } : { group_id: props.group }),
}));
const { given, wrong: wrongAddress } = useAddress(
  () =>
    how.value === "named"
      ? { on: holding(named.value, known.value), written: named.value }
      : { on: how.value === "next" ? on.value : undefined, written: "", next: next.value },
  () => props.machines,
);
const help = computed(() => {
  if (how.value !== "next" || !given.value) return "";
  return some(given.value) + (props.like ? `, as ${props.like.name} keeps its own` : "");
});

watch(
  () => {
    if (wrongAddress.value) return undefined;
    if (how.value === "dhcp") return {};
    if (how.value === "named") return named.value.trim() ? { address: named.value, fixed: true } : undefined;
    return on.value && { next_free_on: on.value.id, next_free_after: after.value?.ip, fixed: true };
  },
  (now) => (asked.value = now),
  { immediate: true },
);
</script>

<template>
  <div class="nb-form">
    <SelectField
      v-model="how"
      label="Address"
      :options="hows"
      :help="help"
      :wrong="networks.error.value || (how === 'named' ? '' : wrongAddress || wrong)"
    />
    <BaseField
      v-if="how === 'named'"
      v-model="named"
      label="IP address"
      help="Netboot writes it into the installed system."
      :wrong="wrongAddress || wrong"
    />
    <SelectField
      v-else-if="how === 'next' && !usual && known.length > 1"
      v-model="network"
      label="Network"
      :options="known.map(({ id, name }) => ({ value: id, name }))"
    />
  </div>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from "vue";
import { useRouter } from "vue-router";

import AddressMap from "@/components/AddressMap.vue";
import BaseMenu from "@/components/BaseMenu.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseTile from "@/components/BaseTile.vue";
import CannotDelete from "@/components/CannotDelete.vue";
import MenuItem from "@/components/MenuItem.vue";
import PageHero from "@/components/PageHero.vue";
import { useAction } from "@/composables/useAction";
import { useCopy } from "@/composables/useCopy";
import { nextFree, onIt, type NetworkInFull } from "@/features/networks/api";
import DeleteNetwork from "@/features/networks/components/DeleteNetwork.vue";
import NetworkFacts from "@/features/networks/components/NetworkFacts.vue";
import NetworkForm from "@/features/networks/components/NetworkForm.vue";
import WhoHasWhich from "@/features/networks/components/WhoHasWhich.vue";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";
import { blockOf, fromTo } from "@/utils/addresses";
import { pageOf } from "@/utils/pages";
import { count, sentence } from "@/utils/words";

const props = defineProps<{ network: NetworkInFull }>();
const emit = defineEmits<{ changed: [] }>();

const router = useRouter();
const session = useSessionStore();
const toasts = useToastsStore();
const may = computed(() => session.can("operator"));

const about = computed(() => {
  const { machines, others } = onIt(props.network);
  const ours = machines ? count(machines, "machine") : others ? "none of your machines" : "nobody on it yet";
  const all = others ? `${ours} and ${count(others, "other")}` : ours;
  const comment = props.network.comment.split("\n").filter(Boolean).map(sentence);
  return [`${props.network.subnet}, ${all}.`, ...comment].join(" ");
});
const addresses = computed(() => {
  const block = blockOf(props.network.subnet);
  return block && fromTo(block);
});

// ---- the next free address

const { copy, copied } = useCopy();
const { run, error } = useAction(async () => {
  const address = await nextFree(props.network.id);
  if (!address) {
    toasts.failed("No address is free here.", `Every one of ${props.network.name} is in use.`);
    return;
  }
  await copy(address);
  toasts.done(copied.value ? `${address} is free, and copied.` : `${address} is free.`);
});
async function copyFree(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("That did not work.", error.value);
}

// ---- deleting it, which waits for its machines

const deleting = ref(false);
const inTheWay = computed(() => {
  const machines = props.network.addresses.filter((one) => one.kind === "machine").map((one) => one.machine);
  return [...new Map(machines.map((machine) => [machine?.id, machine])).values()].filter((machine) => machine !== null);
});
const why = computed(() => {
  const machines = count(inTheWay.value.length, "machine");
  return inTheWay.value.length === 1
    ? `${machines} has an address on it. Move it to another network first, or have it take its address from DHCP.`
    : `${machines} have an address on it. Move them to another network first, or have them take their address from DHCP.`;
});
const form = useTemplateRef("form");
function deleted(): void {
  form.value?.undo(); // there is nothing left to save it to
  void router.push({ name: "networks" });
}
</script>

<template>
  <PageHero :title="network.name">
    <template #picture><BasePicture icon="diagram-3" colour="teal" size="xl" /></template>
    {{ about }}
    <template #acts>
      <BaseMenu>
        <MenuItem icon="geo-alt" @click="copyFree">Next free address</MenuItem>
        <template v-if="may">
          <hr class="dropdown-divider" />
          <MenuItem icon="trash3" bad @click="deleting = true">Delete…</MenuItem>
        </template>
      </BaseMenu>
    </template>
  </PageHero>
  <BaseTile title="Its addresses" :note="addresses">
    <AddressMap :of="network" size="lg" @machine="(one) => router.push(pageOf('machine', one))" />
  </BaseTile>
  <div class="grid">
    <WhoHasWhich class="g-col-12 g-col-lg-7 align-self-start" :network="network" @changed="emit('changed')" />
    <NetworkForm v-if="may" ref="form" class="g-col-12 g-col-lg-5" :network="network" @changed="emit('changed')" />
    <BaseTile v-else class="g-col-12 g-col-lg-5 align-self-start" title="What machines are told">
      <NetworkFacts :network="network" all />
      <p class="form-text">A machine that sets one of these for itself keeps its own.</p>
    </BaseTile>
  </div>
  <CannotDelete
    v-if="deleting && inTheWay.length"
    :title="`${network.name} can’t be deleted yet`"
    :lead="why"
    :machines="inTheWay"
    @close="deleting = false"
  />
  <DeleteNetwork v-else-if="deleting" :network="network" @close="deleting = false" @deleted="deleted" />
</template>

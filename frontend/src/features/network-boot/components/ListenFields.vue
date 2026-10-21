<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";

import BaseField from "@/components/BaseField.vue";
import FoldTile from "@/components/FoldTile.vue";
import type { NetworkBoot, NetworkBootSettings } from "@/features/network-boot/api";
import { listensAt } from "@/utils/addresses";
import { notRunning } from "@/utils/running";

// Where TFTP and DHCP listen, and HTTP where machines have that for themselves. Hardly anybody changes that, so it is folded away until something about it is worth a look:
// somebody has said a place, or one of them cannot run there, or what was written is refused.
const props = defineProps<{ boot: NetworkBoot; wrong: Readonly<Record<string, string>> }>();
const draft = defineModel<NetworkBootSettings>({ required: true });

const PLACES = ["http_addr", "tftp_addr", "dhcp_addr", "dhcp_proxy_addr"] as const;
const open = ref(false);
for (const worthALook of [
  () => PLACES.some((name) => props.boot.settings[name] !== ""),
  () => notRunning(props.boot).length > 0,
  () => PLACES.some((name) => props.wrong[name]),
])
  watch(worthALook, (so) => (open.value ||= so), { immediate: true });

const dhcpHears = computed(() =>
  listensAt(draft.value.dhcp_addr.trim()).only
    ? "With an address in front it hears only what a relay sends there. Machines ask everybody, on port 67."
    : "Machines ask on port 67.",
);
</script>

<template>
  <FoldTile v-model:open="open" title="Where they listen">
    <div class="nb-form grid">
      <BaseField
        v-model="draft.http_addr"
        class="g-col-12 g-col-sm-6"
        label="HTTP for machines"
        mono
        placeholder="The port of these pages"
        help="A port with no pages on it, for when these are behind HTTPS."
        :wrong="wrong.http_addr"
      />
      <BaseField
        v-model="draft.tftp_addr"
        class="g-col-12 g-col-sm-6"
        label="TFTP"
        mono
        placeholder=":69"
        help="Firmware asks on port 69."
        :wrong="wrong.tftp_addr"
      />
      <BaseField
        v-model="draft.dhcp_addr"
        class="g-col-12 g-col-sm-6"
        label="DHCP"
        mono
        placeholder=":67"
        :help="dhcpHears"
        :wrong="wrong.dhcp_addr"
      />
      <BaseField
        v-model="draft.dhcp_proxy_addr"
        class="g-col-12 g-col-sm-6"
        label="Boot server requests"
        mono
        placeholder=":4011"
        help="Only beside your DHCP server."
        :wrong="wrong.dhcp_proxy_addr"
      />
    </div>
    <p class="form-text">
      A port, or an address and a port to answer on one network only. A change moves them as soon as it is saved.
    </p>
  </FoldTile>
</template>

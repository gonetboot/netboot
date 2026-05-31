<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import { useStatusStore, type Listening, type Status } from "@/stores/status";

// What machines ask of this server, and whether each part of that is there.
const store = useStatusStore();

function dhcp({ dhcp: { mode, in_use, addresses } }: Status): { name: string; runs: string } {
  if (mode !== "server") return { name: "DHCP", runs: "Beside your server" };
  return { name: "DHCP server", runs: addresses ? `${in_use} of ${addresses} in use` : "No range to give from" };
}
const portOf = ({ ports }: Listening): string => `Port ${ports[0]}`;

interface Part {
  icon: string;
  name: string;
  words: string;
  tone: "ok" | "bad" | ""; // nothing for what is off
}
const TONES = { listening: "ok", failed: "bad", off: "", starting: "" } as const;
function part(icon: string, name: string, { status }: Listening, runs: string): Part {
  const words = { off: "Off", starting: "Starting", failed: "Not running", listening: runs }[status];
  return { icon, name, words, tone: TONES[status] };
}
function loaders({ bootloaders: { all, missing } }: Status): Part {
  const about = { icon: "boxes", name: "Bootloaders" };
  if (!missing) return { ...about, words: `All ${all} here`, tone: "ok" };
  return { ...about, words: `${missing} of ${all} missing`, tone: "bad" };
}

const parts = computed((): Part[] => {
  const status = store.status;
  if (!status) return [];
  const { name, runs } = dhcp(status);
  return [
    part("hdd-network", name, status.dhcp, runs),
    part("send", "TFTP", status.tftp, portOf(status.tftp)),
    part("globe2", "HTTP boot", status.http, portOf(status.http)),
    loaders(status),
  ];
});
const note = computed(() => {
  const down = store.failed.length;
  if (down) return `${down} of ${parts.value.length} ${down > 1 ? "are" : "is"} down`;
  return parts.value.some(({ tone }) => tone === "bad") ? "Something is missing" : "Answering";
});
</script>

<template>
  <BaseTile title="This server" :note="parts.length ? note : undefined">
    <ul class="nb-services">
      <li v-for="{ icon, name, words, tone } in parts" :key="icon" :class="{ 'nb-part-bad': tone === 'bad' }">
        <span class="nb-disc" :class="tone && `nb-disc-${tone}`" aria-hidden="true"
          ><i class="bi" :class="tone === 'bad' ? 'bi-exclamation-lg' : `bi-${icon}`"></i
        ></span>
        <span
          ><b>{{ name }}</b
          >{{ words }}</span
        >
      </li>
    </ul>
  </BaseTile>
</template>

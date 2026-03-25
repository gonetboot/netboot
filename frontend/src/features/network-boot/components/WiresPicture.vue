<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { APP_NAME } from "@/content/app";
import type { Mode } from "@/features/network-boot/api";

// Who tells a machine what when it boots, for each way to answer DHCP. The words beside it say the same.
defineProps<{ mode: Mode }>();

interface Teller {
  ours?: boolean;
  top: number; // of its box
  to: number; // where its line reaches the machine
  tells: [words: string, at: number][];
}
const TELLERS: Record<Mode, Teller[]> = {
  off: [
    { top: 6, to: 48, tells: [["address, where", 17]] },
    { ours: true, top: 72, to: 66, tells: [["files", 101]] },
  ],
  proxy: [
    { top: 6, to: 48, tells: [["address", 17]] },
    { ours: true, top: 72, to: 66, tells: [["where, files", 101]] },
  ],
  server: [
    {
      ours: true,
      top: 39,
      to: 56,
      tells: [
        ["address,", 45],
        ["where, files", 74],
      ],
    },
  ],
};

// Bootstrap's icons as the letters that they are in its font, because a drawing can have no elements of the page in it.
const ICONS = { router: "\uf6ec", network: "\uf40d", machine: "\uf411" };

const line = ({ top, to }: Teller): string => `M105 ${top + 17}C141 ${top + 17} 147 ${to} 181 ${to}`;
const head = ({ to }: Teller): string => `M170.5 ${to - 7}l14 7-14 7Z`;
</script>

<template>
  <svg class="nb-wires" viewBox="0 0 233 112" aria-hidden="true">
    <g v-for="teller in TELLERS[mode]" :key="teller.top" :class="{ 'nb-wires-ours': teller.ours }">
      <rect x="1" :y="teller.top" width="103" height="34" rx="11" />
      <text class="nb-wires-icon" x="11" :y="teller.top + 24">{{ teller.ours ? ICONS.network : ICONS.router }}</text>
      <text x="33" :y="teller.top + 21.5">{{ teller.ours ? APP_NAME : "Your DHCP" }}</text>
      <path class="nb-wires-line" :d="line(teller)" />
      <path class="nb-wires-head" :d="head(teller)" />
      <text v-for="[words, at] in teller.tells" :key="at" class="nb-wires-tells" x="145" :y="at">{{ words }}</text>
    </g>
    <g class="nb-wires-machine">
      <rect x="187" y="34" width="44" height="44" rx="12" />
      <text class="nb-wires-icon" x="199" y="66">{{ ICONS.machine }}</text>
    </g>
  </svg>
</template>

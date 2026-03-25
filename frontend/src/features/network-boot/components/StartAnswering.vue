<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AskWindow, { type Change } from "@/components/AskWindow.vue";
import type { Mode } from "@/features/network-boot/api";
import WiresPicture from "@/features/network-boot/components/WiresPicture.vue";

// Asks before DHCP is answered, or answered more than before, because that reaches every machine on the network.
defineProps<{ mode: Exclude<Mode, "off"> }>();
const emit = defineEmits<{ close: []; act: [] }>();

const FROM_HERE: Change[] = [
  { icon: "hdd-stack", what: "Your machines boot from here", more: "Each does what its page says." },
  {
    icon: "plus-lg",
    what: "A machine you have not added goes to its own disk",
    more: "It is listed under Asked to boot.",
  },
];
const STOPS = "Switch it off, and it stops at once";

const WORDS: Record<Exclude<Mode, "off">, { title: string; why: string; act: string; will: Change[] }> = {
  proxy: {
    title: "Start answering DHCP?",
    why: "Every machine that asks to boot on this server’s networks hears from it from now on, besides whatever answers there already.",
    act: "Start answering",
    will: [
      ...FROM_HERE,
      { icon: "router", what: "Your DHCP server goes on as it is", more: "It gives out the addresses." },
      { icon: "arrow-counterclockwise", what: STOPS, more: "Nothing on the machines changes." },
    ],
  },
  server: {
    title: "Start giving out addresses?",
    why: "Every machine that asks for an address on this server’s networks hears from it from now on, besides whatever answers there already.",
    act: "Start giving them out",
    will: [
      ...FROM_HERE,
      {
        icon: "router",
        what: "Another DHCP server there gets in its way",
        more: "Turn that off first, or two machines can be given one address.",
        bad: true,
      },
      { icon: "arrow-counterclockwise", what: STOPS, more: "A machine keeps the address it has for up to 12 hours." },
    ],
  },
};
</script>

<template>
  <AskWindow
    :title="WORDS[mode].title"
    :act="WORDS[mode].act"
    :will="WORDS[mode].will"
    @act="emit('act')"
    @close="emit('close')"
  >
    <template #picture><WiresPicture :mode="mode" /></template>
    {{ WORDS[mode].why }}
  </AskWindow>
</template>

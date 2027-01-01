<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from "vue";

import MachineOpened from "@/features/machines/components/MachineOpened.vue";
import MachinesTile from "@/features/machines/components/MachinesTile.vue";
import type { Picks } from "@/features/machines/composables/usePicks";
import { widthsOf, type Together } from "@/features/machines/fleet";

// The machines as icons, a tile for each group. One at a time opens in place.
const props = defineProps<{ tiles: Together[]; cut: boolean; picks: Picks }>();
const emit = defineEmits<{ changed: [] }>();

const widths = computed(() => widthsOf(props.tiles.map(({ machines }) => machines.length)));

const opened = ref(0);
async function open(id: number, icon: HTMLElement): Promise<void> {
  const was = icon.getBoundingClientRect().top;
  opened.value = opened.value === id ? 0 : id;
  await nextTick();
  // Another that was open above it is gone, and it is to stay under the finger that pressed it.
  const moved = icon.getBoundingClientRect().top - was;
  if (moved) window.scrollBy(0, moved);
  if (opened.value) bringIntoSight(icon, icon.nextElementSibling!);
}

// Escape closes it from wherever the keyboard is in it, and that goes back to its icon.
const all = useTemplateRef<HTMLElement>("all");
function close(): void {
  all.value!.querySelector<HTMLElement>("[aria-expanded=true]")!.focus({ preventScroll: true });
  opened.value = 0;
}

// What opened may reach below the screen, or behind the dock of a phone. It is moved up as far as its icon stays in sight.
function bringIntoSight(top: Element, bottom: Element): void {
  const page = getComputedStyle(document.getElementById("main")!);
  const foot = window.innerHeight - (parseFloat(page.paddingBottom) || 0);
  const below = bottom.getBoundingClientRect().bottom - foot;
  const room = top.getBoundingClientRect().top - (parseFloat(page.paddingTop) || 0);
  const quietly = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (below > 0 && room > 0) window.scrollBy({ top: Math.min(below, room), behavior: quietly ? "instant" : "smooth" });
}
</script>

<template>
  <div ref="all" class="grid nb-fleet">
    <MachinesTile
      v-for="(tile, i) in tiles"
      :key="tile.id"
      v-slot="{ machine, style }"
      class="g-col-12"
      :class="`g-col-sm-${widths[i]} nb-wide-${widths[i]}`"
      :of="tile"
      :cut="cut"
      :opened="opened"
      :picks="picks"
      @open="open"
    >
      <MachineOpened
        :key="machine.id"
        :style="style"
        :machine="machine"
        :group="tile.group"
        @close="close"
        @changed="emit('changed')"
      />
    </MachinesTile>
  </div>
</template>

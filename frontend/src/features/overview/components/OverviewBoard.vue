<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, type Component } from "vue";

import type { Load } from "@/composables/useLoad";
import type { System } from "@/features/media/api";
import type { Installs, Overview, Part, Some } from "@/features/overview/api";
import AskedTile from "@/features/overview/components/AskedTile.vue";
import CannotStartTile from "@/features/overview/components/CannotStartTile.vue";
import FirstSteps from "@/features/overview/components/FirstSteps.vue";
import LastEventsTile from "@/features/overview/components/LastEventsTile.vue";
import MachinesTile from "@/features/overview/components/MachinesTile.vue";
import MonthTile from "@/features/overview/components/MonthTile.vue";
import NeedTile from "@/features/overview/components/NeedTile.vue";
import NowTile from "@/features/overview/components/NowTile.vue";
import ReadyTile from "@/features/overview/components/ReadyTile.vue";
import ServerTile from "@/features/overview/components/ServerTile.vue";
import TroubleTile from "@/features/overview/components/TroubleTile.vue";
import { layout, ROOM, type Wish } from "@/features/overview/layout";
import { useSessionStore } from "@/stores/session";
import { useStatusStore } from "@/stores/status";
import { pageOf } from "@/utils/pages";

// Everything there is to see at a glance, in the order that it matters: what does not run, what goes on, who needs
// somebody, and then the machines and the rest of it. Until the first machine has booted from here there is little of
// that, and what there is to do in its place.
const props = defineProps<{ overview: Overview; systems: System[]; events: Load<Part>; installs: Load<Installs> }>();

interface Tile extends Wish {
  key: string;
  is: Component;
  has?: object;
}

const session = useSessionStore();
const status = useStatusStore();
const tiles = computed((): Tile[] => {
  const { overview, systems, events, installs } = props;
  const { failed } = status;
  const { installing, needing, strangers, groups, alone, begun } = overview;
  // On the first day the first of the steps says it of the bootloaders.
  const missing = status.missing > 0 && begun;
  const wrong = failed.length > 0 || missing;
  const server = { key: "server", is: ServerTile, wide: 4, alone: wrong };
  const may = session.can("operator");
  const media = Math.min(systems.length + (may ? 1 : 0), ROOM);
  const all: (Tile | false)[] = [
    failed.length > 0 && { key: "trouble", is: TroubleTile, has: { failed }, wide: 8, alone: true },
    missing && { key: "loaders", is: CannotStartTile, wide: 8, alone: true },
    wrong && server,
    !begun && { key: "first", is: FirstSteps, has: { overview, systems }, wide: 12, alone: true },
    installing.count > 0 && {
      key: "now",
      is: NowTile,
      has: { installing, machines: overview.machines },
      wide: 6,
      alone: true,
      pictures: seen(installing),
    },
    needing.count > 0 && { key: "need", is: NeedTile, has: { overview }, wide: 3 },
    strangers.count > 0 && { key: "asked", is: AskedTile, has: { strangers }, wide: 3 },
    ...groups
      .filter(({ count }) => count > 0)
      .map((group) => ({
        key: `group ${group.id}`,
        is: MachinesTile,
        has: {
          title: group.name,
          note: group.paused ? "Network boot is off" : group.boot_entry?.name,
          some: group,
          rest: pageOf("group", group),
        },
        ...roomFor(group),
      })),
    alone.count > 0 && {
      key: "alone",
      is: MachinesTile,
      has: { title: "On their own", some: alone, rest: { name: "machines" } },
      ...roomFor(alone, 2),
    },
    !wrong && (begun ? server : { ...server, has: { first: true }, wide: 12, alone: true }),
    begun && { key: "month", is: MonthTile, has: { of: installs }, wide: 3 },
    begun && { key: "lately", is: LastEventsTile, has: { of: events }, wide: 4, alone: true },
    begun &&
      systems.length > 0 && {
        key: "ready",
        is: ReadyTile,
        has: { systems, may },
        wide: Math.min(Math.max(media + 1, 4), 8),
        alone: true,
        pictures: media,
      },
  ];
  return all.filter((tile) => tile !== false);
});
const places = computed(() => layout(tiles.value));

const seen = ({ count }: Some): number => Math.min(count, ROOM);

// roomFor is what the pictures of some machines take in two rows, or in one where they are few.
function roomFor(some: Some, least = 3): Wish {
  const pictures = seen(some);
  const wide =
    pictures <= least ? least : Math.max(3, Math.ceil(pictures / 2) + (pictures > 5 && pictures < 9 ? 1 : 0));
  return { wide, alone: pictures > 6, pictures };
}
</script>

<template>
  <div class="nb-board">
    <div class="nb-board-in">
      <component
        :is="tile.is"
        v-for="(tile, i) in tiles"
        :key="tile.key"
        v-bind="tile.has"
        :class="{ 'nb-slim': places[i]!['--wide'] === 2 }"
        :style="places[i]"
      />
    </div>
  </div>
</template>

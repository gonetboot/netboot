<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, onMounted, useTemplateRef, watch } from "vue";
import { useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BasePills from "@/components/BasePills.vue";
import BaseSegments from "@/components/BaseSegments.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useAsked } from "@/composables/useAsked";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { getFleet, getStrangers } from "@/features/machines/api";
import AddWindow from "@/features/machines/components/AddWindow.vue";
import AskedToBoot from "@/features/machines/components/AskedToBoot.vue";
import MachineIcons from "@/features/machines/components/MachineIcons.vue";
import MachineList from "@/features/machines/components/MachineList.vue";
import PickedBar from "@/features/machines/components/PickedBar.vue";
import { useLook, type Look } from "@/features/machines/composables/useLook";
import { usePicks } from "@/features/machines/composables/usePicks";
import { isPart, LARGE, needFirst, partOf, steady, together, type Part } from "@/features/machines/fleet";
import { useSessionStore } from "@/stores/session";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const may = computed(() => session.can("operator"));

const fleet = useLoad(getFleet);
const strangers = useLoad(getStrangers);
const read = async (): Promise<void> => void (await Promise.all([fleet.load(), strangers.load()]));
useKeepUp(read, 10);

// ---- which of them are shown, which is in the address

const shows = useAsked("show");
const part = computed(() => (isPart(shows.value) ? shows.value : undefined));
const asked = computed(() => "asked" in route.query);

const all = computed(() => fleet.data.value?.items ?? []);
const some = computed(() => partOf(all.value, part.value));

const PILLS: { part?: Part; name: string }[] = [
  { name: "All" },
  { part: "installing", name: "Installing" },
  { part: "need", name: "Needs you" },
  { part: "next", name: "Next boot" },
  { part: "installed", name: "Installed" },
];
const pills = computed(() => [
  ...PILLS.map((one) => ({
    to: { query: { show: one.part } },
    name: one.name,
    count: fleet.data.value && partOf(all.value, one.part).length,
    on: !asked.value && part.value === one.part,
  })),
  { to: { query: { asked: null } }, name: "Asked to boot", count: strangers.data.value?.length, on: asked.value },
]);

const NOTHING: Record<Part, { icon: string; title: string; about: string }> = {
  installing: {
    icon: "arrow-down-short",
    title: "Nothing is installing",
    about: "A machine is here from its boot script until it has started from its own disk.",
  },
  need: {
    icon: "check-lg",
    title: "Nothing needs you",
    about: "A machine is here when its installer stopped or has gone quiet, and when it can’t boot what it is set to.",
  },
  next: {
    icon: "arrow-down-short",
    title: "Nothing is waiting for its next boot",
    about: "A machine is here once it was asked to install, until somebody restarts it.",
  },
  installed: {
    icon: "hdd",
    title: "Nothing is installed yet",
    about: "A machine is here once something was installed on it from Netboot.",
  },
};

const adding = (how: string): RouteLocationRaw => ({ query: { ...route.query, add: how || null } });

// ---- how they are shown

const LOOKS: { value: Look; name: string; icon: string }[] = [
  { value: "icons", name: "Icons", icon: "grid-3x3-gap-fill" },
  { value: "list", name: "List", icon: "list-ul" },
];
const look = useLook();
// Whoever chooses how to see the machines wants to see them, and not those that asked to boot.
watch(look, () => {
  if (asked.value) void router.push({ query: {} });
});
const cut = computed(() => all.value.length >= LARGE);
const inList = steady(() => needFirst(some.value));
const inGroups = steady(() => (cut.value ? needFirst(some.value) : some.value));
const tiles = steady(() => together(inGroups.value, fleet.data.value?.groups ?? []));

// ---- picking several

const picks = usePicks(() => (look.value === "list" ? inList.value : tiles.value.flatMap(({ machines }) => machines)));
const selects = computed(() => may.value && !asked.value && (some.value.length > 0 || picks.on.value));
const select = useTemplateRef<HTMLButtonElement>("select");
async function pick(): Promise<void> {
  if (picks.on.value) picks.end();
  else picks.on.value = true;
  await nextTick();
  select.value?.focus(); // the bar is gone, and what was pressed in it, or the window over it
}
// It goes when the last of them were deleted.
watch(selects, () => {
  if (document.activeElement === select.value) document.getElementById("main")?.focus({ preventScroll: true });
});
watch(asked, picks.end);

// Another page can lead here to pick some, those of a group (pick) before all. That is said once, and the group is put in
// sight.
const wanted = useAsked("pick");
const { value: from } = wanted;
if ("pick" in route.query) {
  picks.on.value = may.value;
  wanted.value = "";
}
onMounted(async () => {
  await read();
  await nextTick();
  if (from) document.getElementById(`group-${from}`)?.scrollIntoView({ block: "center" });
});
</script>

<template>
  <PageHeader find title="Machines">
    <template #tools><BaseSegments v-model="look" label="How to show them" :segments="LOOKS" /></template>
    <RouterLink v-if="may" class="btn btn-primary" :to="adding('')">Add machine</RouterLink>
  </PageHeader>
  <div v-if="all.length || strangers.data.value?.length || asked" class="nb-over-list nb-over-list-row">
    <BasePills label="Which machines" :pills="pills" />
    <button v-if="selects" ref="select" type="button" class="btn btn-sm btn-tile" @click="pick">
      {{ picks.on.value ? "Done" : "Select" }}
    </button>
  </div>
  <BaseLoaded v-if="asked" v-slot="{ data }" :of="strangers" what="the machines that asked to boot">
    <AskedToBoot :strangers="data" @changed="strangers.load" />
  </BaseLoaded>
  <BaseLoaded v-else v-slot="{ data }" :of="fleet" what="the machines">
    <BaseEmptyState v-if="!data.items.length" icon="hdd-stack" title="No machines yet">
      Add one by its name and its MAC, or let it ask: a machine that boots from the network shows up here by itself.
      <template v-if="may" #acts>
        <RouterLink class="btn btn-primary" :to="adding('')">Add machine</RouterLink>
        <RouterLink class="btn btn-soft" :to="adding('several')">Add several at once</RouterLink>
      </template>
    </BaseEmptyState>
    <BaseEmptyState v-else-if="part && !some.length" :icon="NOTHING[part].icon" :title="NOTHING[part].title">
      {{ NOTHING[part].about }}
    </BaseEmptyState>
    <MachineList v-else-if="look === 'list'" :machines="inList" :groups="data.groups" :cut="cut" :picks="picks" />
    <MachineIcons v-else :tiles="tiles" :cut="cut" :picks="picks" @changed="read" />
    <PickedBar v-if="picks.on.value" :machines="picks.machines.value" :fleet="data" @end="pick" @changed="read" />
  </BaseLoaded>
  <AddWindow
    v-if="may && 'add' in route.query && fleet.data.value && (strangers.data.value || strangers.error.value)"
    :fleet="fleet.data.value"
    :strangers="strangers.data.value ?? []"
    @added="read"
  />
</template>

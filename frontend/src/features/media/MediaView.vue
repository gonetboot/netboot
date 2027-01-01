<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseSegments, { type Segment } from "@/components/BaseSegments.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useAction } from "@/composables/useAction";
import { useAsked } from "@/composables/useAsked";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import EntryInUse from "@/features/entries/components/EntryInUse.vue";
import {
  cancelSystem,
  getAgain,
  getBootloaders,
  getStore,
  getSystem,
  getSystems,
  removeSystem,
  type Offer,
  type System,
  type SystemInFull,
} from "@/features/media/api";
import CancelSystem from "@/features/media/components/CancelSystem.vue";
import ComingTile from "@/features/media/components/ComingTile.vue";
import DriversList from "@/features/media/components/DriversList.vue";
import GetAgain from "@/features/media/components/GetAgain.vue";
import GetSystem from "@/features/media/components/GetSystem.vue";
import LoadersTile from "@/features/media/components/LoadersTile.vue";
import RemoveSystem from "@/features/media/components/RemoveSystem.vue";
import StoppedTile from "@/features/media/components/StoppedTile.vue";
import SystemShop from "@/features/media/components/SystemShop.vue";
import SystemTile from "@/features/media/components/SystemTile.vue";
import { onItsWay } from "@/features/media/where";
import { here, lackingLoaders } from "@/features/media/words";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";

const session = useSessionStore();
const toasts = useToastsStore();
const may = computed(() => session.can("operator"));

type Show = "systems" | "drivers";
const asked = useAsked("show");
const show = computed({
  get: (): Show => (asked.value === "drivers" ? "drivers" : "systems"),
  set: (now) => (asked.value = now === "drivers" ? now : ""),
});
const segments: Segment<Show>[] = [
  { value: "systems", name: "Systems" },
  { value: "drivers", name: "Windows drivers" },
];
const adding = ref(false); // drivers

// ---- what is here, and what can be got. What is on its way is looked at every second or two.

const media = useLoad(async () => {
  const [systems, loaders] = await Promise.all([getSystems(), getBootloaders()]);
  return { systems, loaders };
});
const shop = useLoad(getStore);
onMounted(() => {
  void media.load();
  if (may.value) void shop.load();
});

const systems = computed(() => media.data.value?.systems ?? []);
const loaders = computed(() => media.data.value?.loaders.last);
const inState = (state: System["state"]): System[] => systems.value.filter((one) => one.state === state);
const coming = computed(() => inState("coming"));
const gettingLoaders = computed(() => loaders.value?.state === "coming");
const waiting = computed(() => coming.value.length > 0 || gettingLoaders.value);
useKeepUp(media.load, 10, () => !waiting.value);
useKeepUp(media.load, 1.5, () => waiting.value);

const find = (id: number | null): System | undefined => systems.value.find((one) => one.id === id);
const offerOf = ({ system }: System): Offer | undefined => shop.data.value?.items.find(({ id }) => id === system);

// ---- the windows

const getting = ref<{ offer?: Offer } | null>(null);
const again = ref<number | null>(null);
const stopping = ref<number | null>(null);
const removing = ref<SystemInFull | null>(null);
const inUse = ref<SystemInFull | null>(null);

function stop(system: number): void {
  getting.value = null;
  again.value = null;
  stopping.value = system;
}

// ---- what is done at once

const { run, busy, error, fields } = useAction(async (act: () => Promise<void>) => {
  await act();
  await media.load();
});
async function attempt(what: string, act: () => Promise<void>): Promise<void> {
  if (!(await run(act)) && error.value) toasts.failed(what, Object.values(fields.value).join(" ") || error.value);
}

const retry = ({ id, name }: System): Promise<void> =>
  attempt(`${name} can’t be got again.`, async () => toasts.done(...onItsWay(await getAgain(id))));
function getOnceMore(system: System): void {
  if (system.source === "mirror") void retry(system);
  else again.value = system.id;
}
const leave = ({ id }: System): Promise<void> => attempt("That did not work.", () => cancelSystem(id));
const remove = (system: System): Promise<void> =>
  attempt(`${system.name} can’t be removed.`, async () => {
    const full = await getSystem(system.id);
    if (full.machines.length || full.groups.length) inUse.value = full;
    else if (here(full)) removing.value = full;
    else {
      await removeSystem(full.id);
      toasts.done(`${full.name} is removed.`);
    }
  });
</script>

<template>
  <PageHeader find title="Media" lead="The systems this server can hand out, and the ones it can get.">
    <template #tools><BaseSegments v-model="show" label="What to show" :segments="segments" /></template>
    <button v-if="may && show === 'drivers'" type="button" class="btn btn-primary" @click="adding = true">
      Add drivers
    </button>
    <button v-else-if="may && shop.data.value" type="button" class="btn btn-primary" @click="getting = {}">
      Upload an image
    </button>
  </PageHeader>
  <DriversList v-if="show === 'drivers'" v-model:adding="adding" :may="may" />
  <BaseLoaded v-else v-slot="{ data }" :of="media" what="the systems">
    <LoadersTile
      v-if="lackingLoaders(data.loaders) && !gettingLoaders"
      :loaders="data.loaders"
      :may="may"
      @changed="media.load"
    />
    <div v-if="systems.length || gettingLoaders" class="grid nb-systems">
      <StoppedTile
        v-for="system in inState('failed')"
        :key="system.id"
        :system="system"
        :may="may"
        :busy="busy"
        @again="retry(system)"
        @elsewhere="again = system.id"
        @leave="leave(system)"
        @remove="remove(system)"
      />
      <ComingTile v-if="gettingLoaders" :system="loaders!" />
      <ComingTile v-for="system in coming" :key="system.id" :system="system" :may="may" @stop="stopping = system.id" />
      <SystemTile
        v-for="system in inState('ready')"
        :key="system.id"
        :system="system"
        :may="may"
        @again="getOnceMore(system)"
        @remove="remove(system)"
      />
    </div>
    <template v-if="!systems.length">
      <BaseNote v-if="may" icon="info-circle">
        Nothing is here yet. Choose the first system: the boot files of most are fetched in a minute or two, with no
        image to download first.
      </BaseNote>
      <BaseEmptyState v-else icon="disc" title="Nothing is here yet">
        Machines can boot the systems that an operator gets.
      </BaseEmptyState>
    </template>
    <BaseLoaded v-if="may" v-slot="{ data: store }" :of="shop" what="what there is to get">
      <SystemShop
        :title="systems.length ? 'Get another' : 'Get a system'"
        :store="store"
        @get="getting = { offer: $event }"
        @renewed="shop.load"
      />
    </BaseLoaded>
    <LoadersTile v-if="!lackingLoaders(data.loaders)" :loaders="data.loaders" :may="may" @changed="media.load" />
  </BaseLoaded>

  <GetSystem
    v-if="getting && shop.data.value"
    :offers="shop.data.value.items"
    :offer="getting.offer"
    :systems="systems"
    @changed="media.load"
    @stop="stop"
    @close="getting = null"
  />
  <GetAgain
    v-if="find(again)"
    :system="find(again)!"
    :offer="offerOf(find(again)!)"
    @changed="media.load"
    @stop="stop"
    @close="again = null"
  />
  <CancelSystem
    v-if="find(stopping)?.state === 'coming'"
    :system="find(stopping)!"
    @stopped="media.load"
    @close="stopping = null"
  />
  <RemoveSystem
    v-if="removing"
    :system="removing"
    :mirrored="!!offerOf(removing)?.mirror"
    @removed="media.load"
    @close="removing = null"
  />
  <EntryInUse v-if="inUse" :entry="inUse" :title="`${inUse.name} can’t be removed yet`" @close="inUse = null" />
</template>

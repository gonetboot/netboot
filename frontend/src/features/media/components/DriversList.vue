<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { getDrivers, type Driver, type LeftOut } from "@/features/media/api";
import AddDrivers from "@/features/media/components/AddDrivers.vue";
import RemoveDriver from "@/features/media/components/RemoveDriver.vue";
import { aboutDriver, KINDS } from "@/features/media/drivers";
import { amount } from "@/utils/bytes";
import { count } from "@/utils/words";

// The drivers that people have added for Windows, which has most of what a machine needs itself. The button that adds some
// is at the head of the page (adding).
defineProps<{ may?: boolean }>();
const adding = defineModel<boolean>("adding", { required: true });

const drivers = useLoad(getDrivers);
onMounted(drivers.load);
useKeepUp(drivers.load, 10);

const removing = ref<Driver | null>(null);
const left = ref<LeftOut[]>([]);

function added(not: LeftOut[]): void {
  adding.value = false;
  left.value = not;
  void drivers.load();
}
</script>

<template>
  <BaseLoaded v-slot="{ data }" :of="drivers" what="the drivers">
    <BaseTile
      v-if="data.length"
      title="Windows drivers"
      note="Every Windows that is installed gets these, beside those that it has itself"
    >
      <ul class="nb-rows nb-rows-tight">
        <BaseRow v-for="driver in data" :key="driver.id" :name="driver.name" under>
          <template #picture><BasePicture :icon="KINDS[driver.kind].icon" size="sm" /></template>
          {{ aboutDriver(driver) }}
          <template #end>
            <BaseChip class="d-none d-sm-inline-flex">{{ KINDS[driver.kind].name }}</BaseChip>
            <span class="text-nowrap">{{ amount(driver.bytes) }}</span>
            <button
              v-if="may"
              type="button"
              class="btn btn-sm btn-soft"
              :aria-label="`Remove ${driver.name}`"
              @click="removing = driver"
            >
              Remove
            </button>
          </template>
        </BaseRow>
      </ul>
    </BaseTile>
    <BaseEmptyState v-else icon="pci-card-network" title="No drivers yet">
      Windows knows most network cards and disks by itself. Where it does not, as with virtio, it needs a driver from
      here, and every Windows that is installed gets that.
      <template v-if="may" #acts>
        <button type="button" class="btn btn-primary" @click="adding = true">Add drivers</button>
      </template>
    </BaseEmptyState>
  </BaseLoaded>

  <AddDrivers v-if="adding" @added="added" @close="adding = false" />
  <RemoveDriver v-if="removing" :driver="removing" @removed="drivers.load" @close="removing = null" />
  <BaseWindow
    v-if="left.length"
    :title="`${count(left.length, 'driver was', 'drivers were')} left out`"
    lead="All others that were in it are here."
    @close="left = []"
  >
    <ul class="nb-rows nb-rows-tight">
      <BaseRow v-for="one in left" :key="one.name" :name="one.name">{{ one.why }}</BaseRow>
    </ul>
    <template #foot><button type="button" class="btn btn-primary" @click="left = []">Close</button></template>
  </BaseWindow>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { Network } from "@/api/types";
import AddressMap from "@/components/AddressMap.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseTile from "@/components/BaseTile.vue";
import { onIt } from "@/features/networks/api";
import NetworkFacts from "@/features/networks/components/NetworkFacts.vue";
import { pageOf } from "@/utils/pages";

const props = defineProps<{ network: Network }>();

const unused = computed(() => {
  const { machines, others } = onIt(props.network);
  return !machines && !others && !props.network.range_from;
});
</script>

<template>
  <BaseTile>
    <div class="nb-net">
      <div>
        <div class="nb-net-name">
          <BasePicture icon="diagram-3" colour="teal" />
          <div>
            <h2>
              <RouterLink class="stretched-link" :to="pageOf('network', network)">
                {{ network.name }}
              </RouterLink>
            </h2>
            <p v-if="network.comment">{{ network.comment }}</p>
          </div>
        </div>
        <NetworkFacts :network="network" />
      </div>
      <AddressMap :of="network" still>
        <template v-if="unused" #key><p class="nb-map-key">Nobody is on it yet.</p></template>
      </AddressMap>
    </div>
  </BaseTile>
</template>

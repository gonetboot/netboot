<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { RouteLocationRaw } from "vue-router";

import BaseApp from "@/components/BaseApp.vue";
import MachineApp from "@/components/MachineApp.vue";
import type { Some } from "@/features/overview/api";

// As many machines as there is room for in a tile of the overview, in rows of the length that was worked out for it
// (layout.ts), and where the rest of them are.
defineProps<{ some: Some; rest: RouteLocationRaw }>();
</script>

<template>
  <div class="nb-apps nb-apps-even">
    <MachineApp v-for="machine in some.machines" :key="machine.id" :machine="machine" />
    <BaseApp v-if="some.count > some.machines.length" name="and more" :to="rest">
      <span class="nb-ico nb-ico-more">+{{ (some.count - some.machines.length).toLocaleString("en-US") }}</span>
    </BaseApp>
  </div>
</template>

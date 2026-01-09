<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AppDock from "@/components/AppDock.vue";
import AppLost from "@/components/AppLost.vue";
import AppMenu from "@/components/AppMenu.vue";
import { useConnectionStore } from "@/stores/connection";

// What every page stands in once somebody is signed in.
const connection = useConnectionStore();
</script>

<template>
  <div class="nb-frame">
    <AppMenu />
    <main id="main" tabindex="-1" class="nb-main">
      <div class="nb-in" :class="{ 'nb-stale': connection.lost }">
        <AppLost />
        <slot />
      </div>
    </main>
    <AppDock />
  </div>
</template>

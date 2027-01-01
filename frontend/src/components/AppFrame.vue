<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, onScopeDispose } from "vue";

import { onChange } from "@/api/http";
import AppDock from "@/components/AppDock.vue";
import AppLost from "@/components/AppLost.vue";
import AppMenu from "@/components/AppMenu.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useConnectionStore } from "@/stores/connection";
import { useStatusStore } from "@/stores/status";

// What every page stands in once somebody is signed in.
const connection = useConnectionStore();

// What the menu says is read again every few seconds, and at once when something was changed here. Not before the next
// turn, though: to sign out is a change too, and nobody is there to ask afterwards.
const status = useStatusStore();
onMounted(status.read);
useKeepUp(status.read, 10);
let soon = 0;
onScopeDispose(
  onChange(() => {
    window.clearTimeout(soon);
    soon = window.setTimeout(status.read);
  }),
);
onScopeDispose(() => window.clearTimeout(soon));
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

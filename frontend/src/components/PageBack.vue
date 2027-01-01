<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { RouteLocationRaw } from "vue-router";

import AppSearch from "@/components/AppSearch.vue";

// What stands above a page that was come to from a list: the way back there, and the search (find).
defineProps<{ to: RouteLocationRaw; find?: boolean }>();
</script>

<template>
  <div class="nb-head nb-head-back">
    <div class="nb-head-words">
      <RouterLink class="nb-back" :to="to"><i class="bi bi-chevron-left" aria-hidden="true"></i><slot /></RouterLink>
    </div>
    <AppSearch v-if="find" />
  </div>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { RouteLocationRaw } from "vue-router";

// What stands above a page that was come to from a list.
defineProps<{ to: RouteLocationRaw }>();
</script>

<template>
  <div class="nb-head">
    <div class="nb-head-words">
      <RouterLink class="nb-back" :to="to"><i class="bi bi-chevron-left" aria-hidden="true"></i><slot /></RouterLink>
    </div>
  </div>
</template>

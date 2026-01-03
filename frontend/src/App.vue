<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watchEffect } from "vue";
import { useRoute } from "vue-router";

import { APP_NAME } from "@/content/app";
import { useTitleStore } from "@/stores/title";

const route = useRoute();
const titles = useTitleStore();

const title = computed(() => titles.own || route.meta.title || "");
watchEffect(() => {
  document.title = title.value ? `${title.value} · ${APP_NAME}` : APP_NAME;
});
</script>

<template>
  <main id="main" tabindex="-1" class="container py-5">
    <RouterView />
  </main>
</template>

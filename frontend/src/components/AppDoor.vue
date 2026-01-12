<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import AppLogo from "@/components/AppLogo.vue";
import { APP_NAME } from "@/content/app";
import { useConnectionStore } from "@/stores/connection";

// A page before somebody is signed in: the logo, a title, and one tile with what there is to do.
const props = defineProps<{ title: string; lead?: string; foot?: string }>();

const connection = useConnectionStore();
onMounted(() => {
  if (!props.foot && !connection.version) void connection.ask();
});
</script>

<template>
  <main id="main" tabindex="-1" class="nb-door">
    <div class="nb-door-in">
      <AppLogo large />
      <h1>{{ title }}</h1>
      <p v-if="lead">{{ lead }}</p>
      <div class="card">
        <div class="card-body"><slot /></div>
      </div>
    </div>
    <p class="nb-door-foot">{{ foot ?? (connection.version && `${APP_NAME} ${connection.version}`) }}</p>
  </main>
</template>

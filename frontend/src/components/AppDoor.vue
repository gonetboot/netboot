<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import DoorTile from "@/components/DoorTile.vue";
import { APP_NAME } from "@/content/app";
import { useConnectionStore } from "@/stores/connection";

// A page before somebody is signed in: what there is to do, and beneath it which Netboot this is, or something else (foot).
const props = defineProps<{ title: string; lead?: string; foot?: string }>();

const connection = useConnectionStore();
onMounted(() => {
  if (!props.foot && !connection.version) void connection.ask();
});
</script>

<template>
  <main id="main" tabindex="-1" class="nb-door">
    <DoorTile :title="title" :lead="lead"><slot /></DoorTile>
    <p class="nb-door-foot">{{ foot ?? (connection.version && `${APP_NAME} ${connection.version}`) }}</p>
  </main>
</template>

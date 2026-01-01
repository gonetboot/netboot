<script setup lang="ts">
import { onMounted, ref } from "vue";

import client, { errorMessage } from "@/api/client";
import type { Health } from "@/types/api";

const health = ref<Health | null>(null);
const error = ref("");

onMounted(async () => {
  try {
    health.value = (await client.get<Health>("/health")).data;
  } catch (e) {
    error.value = errorMessage(e);
  }
});
</script>

<template>
  <h1 class="h4">Netboot</h1>
  <p class="text-body-secondary">network boot and unattended installs for bare metal and virtual machines</p>
  <div v-if="error" class="alert alert-danger">{{ error }}</div>
  <dl v-else-if="health" class="row">
    <dt class="col-sm-2">Status</dt>
    <dd class="col-sm-10">{{ health.status }}</dd>
    <dt class="col-sm-2">Version</dt>
    <dd class="col-sm-10">{{ health.version }}</dd>
    <dt class="col-sm-2">Database</dt>
    <dd class="col-sm-10">{{ health.database }}</dd>
  </dl>
</template>

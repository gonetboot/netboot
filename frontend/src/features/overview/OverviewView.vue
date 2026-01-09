<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import PageHeader from "@/components/PageHeader.vue";
import { day, greeting } from "@/utils/time";

const now = new Date();
</script>

<template>
  <PageHeader :title="greeting(now)" :lead="day(now)" />
  <section class="card">
    <div class="card-body">The server is running. Its pages come one after another from here on.</div>
  </section>
</template>

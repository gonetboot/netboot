<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseEmptyState from "@/components/BaseEmptyState.vue";
import PageBack from "@/components/PageBack.vue";
</script>

<template>
  <PageBack :to="{ name: 'overview' }">Overview</PageBack>
  <BaseEmptyState level="h1" icon="signpost-split" title="There is nothing here">
    This address is not a page.
    <template #acts>
      <RouterLink class="btn btn-primary" :to="{ name: 'overview' }">Go to the overview</RouterLink>
    </template>
  </BaseEmptyState>
</template>

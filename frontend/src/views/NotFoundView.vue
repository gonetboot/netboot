<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useRoute, useRouter } from "vue-router";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import PageBack from "@/components/PageBack.vue";
import { ROLES } from "@/content/roles";
import { useSessionStore } from "@/stores/session";

// An address that leads nowhere, or to a page that is for others. The router shows this for both, at the address that was
// asked for (guards.ts), so which of the two it is can be found out from that.
const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const needed = computed(() => router.resolve(route.path).meta.role);
</script>

<template>
  <PageBack find :to="{ name: 'overview' }">Overview</PageBack>
  <BaseEmptyState
    v-if="needed && session.me"
    level="h1"
    icon="lock-fill"
    :title="`This page is for ${needed === 'admin' ? 'admins' : 'operators and admins'}`"
  >
    You are signed in as {{ session.me.username }}, {{ ROLES[session.me.role].one }}. Ask an admin if you need more.
    <template #acts>
      <RouterLink class="btn btn-primary" :to="{ name: 'overview' }">Go to the overview</RouterLink>
    </template>
  </BaseEmptyState>
  <BaseEmptyState v-else level="h1" icon="signpost-split" title="There is nothing here">
    This address is not a page.
    <template #acts>
      <RouterLink class="btn btn-primary" :to="{ name: 'overview' }">Go to the overview</RouterLink>
    </template>
  </BaseEmptyState>
</template>

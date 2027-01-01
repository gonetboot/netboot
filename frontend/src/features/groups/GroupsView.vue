<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { getGroups } from "@/features/groups/api";
import AddGroup from "@/features/groups/components/AddGroup.vue";
import GroupTile from "@/features/groups/components/GroupTile.vue";
import { useSessionStore } from "@/stores/session";

const session = useSessionStore();
const may = computed(() => session.can("operator"));

const groups = useLoad(getGroups);
onMounted(groups.load);
useKeepUp(groups.load, 10);

const adding = ref(false);
</script>

<template>
  <PageHeader find title="Groups" lead="Machines that boot the same thing, set in one place.">
    <button v-if="may" type="button" class="btn btn-primary" @click="adding = true">Add group</button>
  </PageHeader>
  <BaseLoaded v-slot="{ data }" :of="groups" what="the groups">
    <div v-if="data.length" class="grid">
      <GroupTile v-for="group in data" :key="group.id" class="g-col-12 g-col-lg-6" :group="group" />
    </div>
    <BaseEmptyState v-else icon="collection" title="No groups yet">
      A group says what its machines boot, which disk they use and what their answer files are told, so you set it once.
      <template v-if="may" #acts>
        <button type="button" class="btn btn-primary" @click="adding = true">Add group</button>
      </template>
    </BaseEmptyState>
  </BaseLoaded>
  <AddGroup v-if="adding" @close="adding = false" @added="groups.load" />
</template>

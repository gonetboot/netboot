<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getGroup, getLately } from "@/features/groups/api";
import GroupDetail from "@/features/groups/components/GroupDetail.vue";

const props = defineProps<{ id: string }>();

const group = useLoad(() => getGroup(props.id));
const lately = useLoad(() => getLately(props.id));
const read = async (): Promise<void> => void (await Promise.all([group.load(), lately.load()]));
onMounted(read);
useKeepUp(read, 10);
usePageTitle(computed(() => group.data.value?.name ?? ""));
</script>

<template>
  <PageBack find :to="{ name: 'groups' }">Groups</PageBack>
  <BaseLoaded v-slot="{ data }" :of="group" what="the group">
    <GroupDetail :group="data" :lately="lately" @changed="read" />
  </BaseLoaded>
</template>

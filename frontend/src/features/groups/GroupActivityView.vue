<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getGroup } from "@/features/groups/api";
import EventDays from "@/features/overview/components/EventDays.vue";
import { useEvents } from "@/features/overview/composables/useEvents";

const props = defineProps<{ id: string }>();

const group = useLoad(() => getGroup(props.id));
onMounted(group.load);
const its = useEvents(props.id);
usePageTitle(computed(() => group.data.value?.name ?? ""));
</script>

<template>
  <PageBack find :to="{ name: 'group', params: { id } }">{{ group.data.value?.name ?? "Group" }}</PageBack>
  <BaseLoaded v-slot="{ data }" :of="group" what="the group">
    <PageHeader title="What happened" :lead="`To the machines in ${data.name}, kept for 90 days.`" />
    <EventDays :of="its" whose="one of its machines" />
  </BaseLoaded>
</template>

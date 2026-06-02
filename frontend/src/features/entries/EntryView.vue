<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getEntry } from "@/features/entries/api";
import EntryDetail from "@/features/entries/components/EntryDetail.vue";

const props = defineProps<{ id: string }>();

const entry = useLoad(() => getEntry(props.id));
onMounted(entry.load);
useKeepUp(entry.load, 10);
usePageTitle(computed(() => entry.data.value?.name ?? ""));
</script>

<template>
  <PageBack find :to="{ name: 'boot-entries' }">Boot entries</PageBack>
  <BaseLoaded v-slot="{ data }" :of="entry" what="the boot entry">
    <EntryDetail :entry="data" @changed="entry.load" />
  </BaseLoaded>
</template>

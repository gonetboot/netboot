<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useItsName } from "@/composables/useItsName";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { getEntry } from "@/features/entries/api";
import EntryDetail from "@/features/entries/components/EntryDetail.vue";

const props = defineProps<{ id: number }>();

const entry = useLoad(() => getEntry(props.id));
onMounted(entry.load);
useKeepUp(entry.load, 10);
useItsName(props.id, () => entry.data.value?.name);
</script>

<template>
  <PageBack find :to="{ name: 'boot-entries' }">Boot entries</PageBack>
  <BaseLoaded v-slot="{ data }" :of="entry" what="the boot entry">
    <EntryDetail :entry="data" @changed="entry.load" />
  </BaseLoaded>
</template>

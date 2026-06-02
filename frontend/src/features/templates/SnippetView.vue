<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getSnippet } from "@/features/templates/api";
import SnippetDetail from "@/features/templates/components/SnippetDetail.vue";

const props = defineProps<{ id: string }>();

const snippet = useLoad(() => getSnippet(props.id));
onMounted(snippet.load);
usePageTitle(computed(() => snippet.data.value?.name ?? ""));
</script>

<template>
  <PageBack :to="{ name: 'templates', query: { show: 'snippets' } }" find>Snippets</PageBack>
  <BaseLoaded v-slot="{ data }" :of="snippet" what="the snippet">
    <SnippetDetail :snippet="data" :read="snippet.load" @saved="(now) => (snippet.data.value = now)" />
  </BaseLoaded>
</template>

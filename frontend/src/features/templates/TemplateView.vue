<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getTemplate } from "@/features/templates/api";
import TemplateDetail from "@/features/templates/components/TemplateDetail.vue";

const props = defineProps<{ id: string }>();

const template = useLoad(() => getTemplate(props.id));
onMounted(template.load);
usePageTitle(computed(() => template.data.value?.name ?? ""));
</script>

<template>
  <PageBack :to="{ name: 'templates' }" find>Templates</PageBack>
  <BaseLoaded v-slot="{ data }" :of="template" what="the template">
    <TemplateDetail :template="data" :read="template.load" @saved="(now) => (template.data.value = now)" />
  </BaseLoaded>
</template>

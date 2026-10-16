<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useItsName } from "@/composables/useItsName";
import { useLoad } from "@/composables/useLoad";
import { getTemplate } from "@/features/templates/api";
import TemplateDetail from "@/features/templates/components/TemplateDetail.vue";

const props = defineProps<{ id: number }>();

const template = useLoad(() => getTemplate(props.id));
onMounted(template.load);
useItsName(props.id, () => template.data.value?.name);
</script>

<template>
  <PageBack :to="{ name: 'templates' }" find>Templates</PageBack>
  <BaseLoaded v-slot="{ data }" :of="template" what="the template">
    <TemplateDetail :template="data" :read="template.load" @saved="(now) => (template.data.value = now)" />
  </BaseLoaded>
</template>

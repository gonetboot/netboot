<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, shallowRef, watch } from "vue";
import { useRoute, useRouter } from "vue-router";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useLoad } from "@/composables/useLoad";
import { lookUp, type PageOfOne } from "@/utils/pages";

// A page about one thing, which its address has the name of. The number of that is known when a link led here, and looked up
// otherwise. The page goes in the slot, and stays with this one whatever it is called later.
const props = defineProps<{ page: PageOfOne }>();

const route = useRoute();
const router = useRouter();

const id = shallowRef(route.meta.id);
const name = String(route.params.name);
const found = useLoad(async () => (id.value ??= await lookUp(props.page, name)));
if (id.value === undefined) void found.load();
watch(id, (is) => void (route.meta.id = is));

const list = computed(() => router.resolve({ name: route.meta.part }));
</script>

<template>
  <slot v-if="id !== undefined" :id="id" />
  <template v-else>
    <PageBack :to="list" :find="!route.meta.part?.startsWith('settings')">{{ list.meta.title }}</PageBack>
    <BaseLoaded :of="found" what="the page" />
  </template>
</template>

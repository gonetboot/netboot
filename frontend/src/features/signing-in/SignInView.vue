<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useRoute, useRouter } from "vue-router";

import AppDoor from "@/components/AppDoor.vue";
import SigningIn from "@/components/SigningIn.vue";
import { APP_NAME } from "@/content/app";
import { next } from "@/utils/next";

const route = useRoute();
const router = useRouter();
const goOn = computed(() => next(route.query.next));
</script>

<template>
  <AppDoor :title="`Sign in to ${APP_NAME}`">
    <SigningIn :next="goOn" :then="() => router.push(goOn)" />
  </AppDoor>
</template>

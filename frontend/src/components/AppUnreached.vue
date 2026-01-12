<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { NOT_REACHED } from "@/api/http";
import AppDoor from "@/components/AppDoor.vue";
import { APP_NAME } from "@/content/app";
import { useSessionStore } from "@/stores/session";

// In place of a page when the server could not say who is signed in, so that there is no telling what to show.
defineEmits<{ retry: [] }>();
const session = useSessionStore();
const lost = computed(() => session.trouble === NOT_REACHED);
</script>

<template>
  <AppDoor
    :title="lost ? `${APP_NAME} does not answer` : `Something is wrong with ${APP_NAME}`"
    :lead="lost ? 'The page keeps trying, and goes on by itself.' : session.trouble"
  >
    <button type="button" class="btn btn-primary" @click="$emit('retry')">Try now</button>
  </AppDoor>
</template>

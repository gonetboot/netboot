<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import DoorTile from "@/components/DoorTile.vue";
import SignInForm from "@/components/SignInForm.vue";
import { APP_NAME } from "@/content/app";
import type { Way } from "@/features/ways/api";

// The sign-in page as it comes out with what is on: the real one, small, and with nothing to press.
const props = defineProps<{ ways: Way[] }>();

const buttons = computed(() =>
  props.ways.flatMap(({ kind, name, on }) => (on && kind !== "directory" ? [{ kind, name }] : [])),
);
</script>

<template>
  <div class="nb-seen" inert aria-hidden="true">
    <DoorTile :title="`Sign in to ${APP_NAME}`"><SignInForm :ways="buttons" shown /></DoorTile>
  </div>
</template>

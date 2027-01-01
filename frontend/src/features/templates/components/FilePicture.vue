<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BasePicture from "@/components/BasePicture.vue";
import SheetPicture from "@/components/SheetPicture.vue";
import type { Kind } from "@/features/templates/api";

// An answer file is a sheet, and a snippet a piece of one.
defineProps<{ kind: Kind; system?: string; size?: "sm" | "xl" }>();
</script>

<template>
  <BasePicture v-if="kind === 'snippet'" icon="puzzle" :size="size" />
  <SheetPicture v-else :system="system ?? ''" :size="size" />
</template>

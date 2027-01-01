<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseChip from "@/components/BaseChip.vue";
import { ROLES, type AnyRole } from "@/content/roles";

defineProps<{ role: AnyRole }>();

const TONES = { viewer: undefined, operator: "primary", admin: "violet" } as const;
</script>

<template>
  <BaseChip v-if="role" :tone="TONES[role]">{{ ROLES[role].name }}</BaseChip>
  <BaseChip v-else>No role</BaseChip>
</template>

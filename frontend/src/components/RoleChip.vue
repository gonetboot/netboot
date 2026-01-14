<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseChip from "@/components/BaseChip.vue";
import { ROLES, type Role } from "@/content/roles";

defineProps<{ role: Role }>();

const TONES = { viewer: undefined, operator: "primary", admin: "violet" } as const;
</script>

<template>
  <BaseChip :tone="TONES[role]">{{ ROLES[role].name }}</BaseChip>
</template>

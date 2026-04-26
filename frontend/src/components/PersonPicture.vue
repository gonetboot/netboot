<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BasePicture from "@/components/BasePicture.vue";
import { ROLES, type AnyRole } from "@/content/roles";

// Somebody, in the colour of their role, and in none when they cannot sign in.
defineProps<{ role: AnyRole; off?: boolean; size?: "sm" | "lg" | "xl" }>();
</script>

<template>
  <BasePicture icon="person-fill" round :size="size" :colour="off || !role ? 'grey' : ROLES[role].colour" />
</template>

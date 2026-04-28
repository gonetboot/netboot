<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AppLogo from "@/components/AppLogo.vue";

// What there is to do before somebody is signed in: the logo, a title, and one tile. A page has it in an AppDoor.
defineProps<{ title: string; lead?: string }>();
</script>

<template>
  <div class="nb-door-in">
    <AppLogo large />
    <h1>{{ title }}</h1>
    <p v-if="lead">{{ lead }}</p>
    <div class="card">
      <div class="card-body"><slot /></div>
    </div>
  </div>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AppLogo from "@/components/AppLogo.vue";
import AppMenuEntry from "@/components/AppMenuEntry.vue";
import AppPerson from "@/components/AppPerson.vue";
import { APP_NAME } from "@/content/app";
import { MENU } from "@/content/menu";
import { useThemeStore } from "@/stores/theme";

const theme = useThemeStore();
</script>

<template>
  <nav class="nb-side" aria-label="Main">
    <RouterLink class="nb-brand" :to="{ name: 'overview' }">
      <AppLogo />
      <span>{{ APP_NAME }}</span>
    </RouterLink>
    <template v-for="group in MENU" :key="group.title ?? ''">
      <span v-if="group.title" class="nb-side-title">{{ group.title }}</span>
      <AppMenuEntry v-for="part in group.parts" :key="part.to" class="nb-entry" :part="part" />
    </template>
    <div class="nb-side-foot">
      <div class="nb-side-me">
        <AppPerson />
        <button type="button" class="nb-entry" aria-label="Light or dark" title="Light or dark" @click="theme.flip()">
          <i class="bi bi-circle-half" aria-hidden="true"></i>
        </button>
      </div>
    </div>
  </nav>
</template>

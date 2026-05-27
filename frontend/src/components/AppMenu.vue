<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import AppAlarm from "@/components/AppAlarm.vue";
import AppLogo from "@/components/AppLogo.vue";
import AppMenuEntry from "@/components/AppMenuEntry.vue";
import AppPerson from "@/components/AppPerson.vue";
import BaseSquare from "@/components/BaseSquare.vue";
import { useMenu } from "@/composables/useMenu";
import { APP_NAME } from "@/content/app";
import { TO_SETTINGS } from "@/content/menu";
import { useStatusStore } from "@/stores/status";
import { useThemeStore } from "@/stores/theme";

// The menu at the left. In the settings it is theirs, with the way back at its top.
const theme = useThemeStore();
const status = useStatusStore();
const { here, inSettings, menu, settings } = useMenu();
</script>

<template>
  <nav class="nb-side" :aria-label="inSettings ? 'Settings' : 'Main'">
    <RouterLink class="nb-brand" :to="{ name: 'overview' }">
      <AppLogo />
      <span>{{ APP_NAME }}</span>
    </RouterLink>
    <RouterLink v-if="inSettings" class="nb-entry" :to="{ name: 'overview' }" title="Back from the settings">
      <BaseSquare icon="chevron-left" class="nb-square-back" />
      <span>Settings</span>
    </RouterLink>
    <template v-for="group in inSettings ? settings : menu" :key="group.title ?? ''">
      <span v-if="group.title" class="nb-side-title">{{ group.title }}</span>
      <AppMenuEntry
        v-for="part in group.parts"
        :key="part.to"
        class="nb-entry"
        :part="part"
        :here="part.to === here"
        :count="part.counts && status.status?.counts[part.counts]"
      />
    </template>
    <div class="nb-side-foot">
      <div role="status">
        <AppAlarm v-for="alarm in status.alarms" :key="alarm.to" :alarm="alarm" />
      </div>
      <AppMenuEntry v-if="!inSettings" class="nb-entry" :part="TO_SETTINGS" />
      <div class="nb-side-me">
        <AppPerson />
        <button type="button" class="nb-entry" aria-label="Light or dark" title="Light or dark" @click="theme.flip()">
          <i class="bi bi-circle-half" aria-hidden="true"></i>
        </button>
      </div>
    </div>
  </nav>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from "vue";

import AppAlarm from "@/components/AppAlarm.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import { useMenu } from "@/composables/useMenu";
import { useSignOut } from "@/composables/useSignOut";
import { DOCK, TO_SETTINGS } from "@/content/menu";
import { ROLES } from "@/content/roles";
import { useSessionStore } from "@/stores/session";
import { useStatusStore } from "@/stores/status";
import { useThemeStore } from "@/stores/theme";

// What a phone has no room for in the dock. As the menu of a larger screen does, it turns into that of the settings, and
// begins there for whoever is in them.
defineEmits<{ close: [] }>();

const session = useSessionStore();
const status = useStatusStore();
const theme = useThemeStore();
const { signOut, leaving } = useSignOut();
const { here, inSettings, menu, settings } = useMenu();

const showsSettings = ref(inSettings.value);
const window = useTemplateRef("window");
async function turn(): Promise<void> {
  showsSettings.value = !showsSettings.value;
  await nextTick();
  window.value?.focus(); // what was pressed is gone, and the keyboard would be with it
}

const rest = computed(() => menu.value.flatMap((group) => group.parts).filter((part) => !DOCK.includes(part.to)));
</script>

<template>
  <BaseWindow ref="window" :title="showsSettings ? 'Settings' : 'More'" @close="$emit('close')">
    <AppAlarm v-for="alarm in status.alarms" :key="alarm.to" :alarm="alarm" @click="$emit('close')" />
    <nav v-if="showsSettings" class="nb-more" aria-label="Settings">
      <template v-for="group in settings" :key="group.title">
        <h3>{{ group.title }}</h3>
        <div class="nb-apps">
          <RouterLink
            v-for="part in group.parts"
            :key="part.to"
            class="nb-app"
            :class="{ active: part.to === here }"
            :aria-current="part.to === here ? 'page' : undefined"
            :to="{ name: part.to }"
          >
            <BasePicture :icon="part.icon" :colour="part.colour" />
            <span>{{ part.name }}</span>
          </RouterLink>
        </div>
      </template>
    </nav>
    <template v-else>
      <div class="nb-apps">
        <RouterLink v-for="part in rest" :key="part.to" class="nb-app" :to="{ name: part.to }">
          <BasePicture :icon="part.icon" :colour="part.colour" />
          <span>{{ part.name }}</span>
        </RouterLink>
        <button type="button" class="nb-app" @click="turn">
          <BasePicture :icon="TO_SETTINGS.icon" :colour="TO_SETTINGS.colour" />
          <span>{{ TO_SETTINGS.name }}</span>
        </button>
      </div>
      <ul v-if="session.me" class="nb-soft nb-rows nb-rows-tight">
        <BaseRow :name="session.me.username" :to="{ name: 'settings-account' }">
          <template #picture><PersonPicture :role="session.me.role" size="sm" /></template>
          {{ [session.me.full_name, ROLES[session.me.role].one].filter(Boolean).join(", ") }}
        </BaseRow>
      </ul>
    </template>
    <template #foot>
      <template v-if="showsSettings">
        <button type="button" class="btn btn-soft" @click="turn">
          <i class="bi bi-chevron-left" aria-hidden="true"></i>Everything else
        </button>
      </template>
      <template v-else>
        <button type="button" class="btn btn-soft" @click="theme.flip()">
          <i class="bi bi-circle-half" aria-hidden="true"></i>Light or dark
        </button>
        <button type="button" class="btn btn-soft" :disabled="leaving" @click="signOut">
          <i class="bi bi-box-arrow-right" aria-hidden="true"></i>Sign out
        </button>
      </template>
    </template>
  </BaseWindow>
</template>

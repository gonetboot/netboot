<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseWindow from "@/components/BaseWindow.vue";
import { useSignOut } from "@/composables/useSignOut";
import { ROLES } from "@/content/roles";
import { useSessionStore } from "@/stores/session";
import { useThemeStore } from "@/stores/theme";

// What a phone has no room for in the dock.
defineEmits<{ close: [] }>();

const session = useSessionStore();
const theme = useThemeStore();
const { signOut, leaving } = useSignOut();
</script>

<template>
  <BaseWindow title="More" @close="$emit('close')">
    <div v-if="session.me" class="nb-soft">
      <div class="nb-row">
        <span class="nb-ico nb-ico-sm nb-ico-round" :class="`nb-${ROLES[session.me.role].colour}`" aria-hidden="true">
          <i class="bi bi-person-fill"></i>
        </span>
        <div class="nb-row-words">
          <b>{{ session.me.username }}</b>
          {{ [session.me.full_name, ROLES[session.me.role].one].filter(Boolean).join(", ") }}
        </div>
      </div>
    </div>
    <template #foot>
      <button type="button" class="btn btn-soft" @click="theme.flip()">
        <i class="bi bi-circle-half" aria-hidden="true"></i>Light or dark
      </button>
      <button type="button" class="btn btn-soft" :disabled="leaving" @click="signOut">
        <i class="bi bi-box-arrow-right" aria-hidden="true"></i>Sign out
      </button>
    </template>
  </BaseWindow>
</template>

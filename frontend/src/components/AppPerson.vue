<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import "bootstrap/js/dist/dropdown";

import BaseSquare from "@/components/BaseSquare.vue";
import MenuItem from "@/components/MenuItem.vue";
import { useSignOut } from "@/composables/useSignOut";
import { ROLES } from "@/content/roles";
import { useSessionStore } from "@/stores/session";

// Whoever is signed in, at the foot of the menu, and what is theirs.
const session = useSessionStore();
const { signOut, leaving } = useSignOut();
</script>

<template>
  <div v-if="session.me" class="dropup">
    <button
      type="button"
      class="nb-entry"
      data-bs-toggle="dropdown"
      data-bs-popper-config='{"strategy":"fixed"}'
      aria-expanded="false"
      :title="session.me.username"
    >
      <BaseSquare icon="person-fill" class="nb-square-me" />
      <span class="text-truncate">{{ session.me.username }}</span>
    </button>
    <div class="dropdown-menu">
      <p class="dropdown-header">Signed in as {{ session.me.username }}, {{ ROLES[session.me.role].one }}</p>
      <MenuItem icon="person" :to="{ name: 'settings-account' }">Your account</MenuItem>
      <MenuItem icon="laptop" :to="{ name: 'settings-sessions' }">Sessions</MenuItem>
      <hr class="dropdown-divider" />
      <MenuItem icon="box-arrow-right" :disabled="leaving" @click="signOut">Sign out</MenuItem>
    </div>
  </div>
</template>

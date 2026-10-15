<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseMenu from "@/components/BaseMenu.vue";
import BaseTile from "@/components/BaseTile.vue";
import MenuItem from "@/components/MenuItem.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { System } from "@/features/media/api";
import { booted, broughtBy } from "@/features/media/words";
import { amount } from "@/utils/bytes";

// A system that is here. It leads to its boot entry, which somebody can have deleted.
const props = defineProps<{ system: System; may?: boolean }>();
defineEmits<{ again: []; remove: [] }>();

const entry = computed(() => {
  const { boot_entry: brought } = props.system;
  return brought ? { name: "boot-entry", params: { id: brought.id } } : undefined;
});
</script>

<template>
  <BaseTile>
    <div class="nb-system">
      <SystemPicture :system="system.icon" />
      <div class="nb-system-words">
        <h2>
          <RouterLink v-if="entry" class="stretched-link" :to="entry">{{ system.name }}</RouterLink>
          <template v-else>{{ system.name }}</template>
        </h2>
        {{ amount(system.bytes) }}, {{ broughtBy(system) }}
        <b>{{ entry ? booted(system) : "It has no boot entry, so nobody can boot it" }}</b>
      </div>
      <BaseMenu v-if="may">
        <MenuItem v-if="entry" icon="power" :to="entry">Open its boot entry</MenuItem>
        <MenuItem icon="arrow-repeat" @click="$emit('again')">Get it again</MenuItem>
        <hr class="dropdown-divider" />
        <MenuItem icon="trash3" bad @click="$emit('remove')">Remove…</MenuItem>
      </BaseMenu>
    </div>
    <p v-if="system.note" class="form-text">{{ system.note }}</p>
  </BaseTile>
</template>

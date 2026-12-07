<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import BaseMenu from "@/components/BaseMenu.vue";
import BaseTile from "@/components/BaseTile.vue";
import MenuItem from "@/components/MenuItem.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useNow } from "@/composables/useNow";
import type { System } from "@/features/media/api";
import { booted, broughtBy, warned } from "@/features/media/words";
import { amount } from "@/utils/bytes";
import { pageOf } from "@/utils/pages";

// A system that is here. It leads to its boot entry, which somebody can have deleted.
const props = defineProps<{ system: System; may?: boolean }>();
defineEmits<{ again: []; remove: [] }>();

const entry = computed(() => props.system.boot_entry && pageOf("boot-entry", props.system.boot_entry));
const now = useNow();
const ends = computed(() => warned(props.system, now.value));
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
        <BaseChip v-if="ends" tone="warning" icon="hourglass-bottom">{{ ends }}</BaseChip>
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

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
import type { RouteLocationRaw } from "vue-router";

export interface Pill {
  to: RouteLocationRaw;
  name: string;
  count?: number;
  on: boolean;
}
</script>

<script setup lang="ts">
import { onMounted, useTemplateRef, watch } from "vue";

// Which of a list are shown. Each is an address, so that it can be gone back to and sent to somebody.
const props = defineProps<{ label: string; pills: Pill[] }>();

// Where there is no room for all of them, the one that is on is pulled into sight. How wide they are is only known once
// they have their numbers, and after that they are left where somebody pulls them.
const nav = useTemplateRef<HTMLElement>("nav");
function pull(): void {
  const on = nav.value?.querySelector("[aria-current]")?.getBoundingClientRect();
  const all = nav.value?.getBoundingClientRect();
  if (!on || !all || (on.left >= all.left && on.right <= all.right)) return;
  nav.value!.scrollLeft += on.left - all.left - (all.width - on.width) / 2;
}
onMounted(pull);
watch(
  [() => props.pills.find(({ on }) => on)?.name, () => props.pills.some(({ count }) => count === undefined)],
  pull,
  {
    flush: "post",
  },
);
</script>

<template>
  <nav ref="nav" class="nb-pills" :aria-label="label">
    <RouterLink v-for="pill in pills" :key="pill.name" :to="pill.to" :aria-current="pill.on ? 'true' : undefined">
      <b v-if="pill.count">{{ pill.count.toLocaleString("en-US") }}</b>{{ pill.name }}
    </RouterLink>
  </nav>
</template>

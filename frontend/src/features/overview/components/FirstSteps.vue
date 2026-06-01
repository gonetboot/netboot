<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseMark from "@/components/BaseMark.vue";
import BasePicture from "@/components/BasePicture.vue";
import { ROLES } from "@/content/roles";
import type { System } from "@/features/media/api";
import { useLoaders } from "@/features/media/loaders";
import type { Overview } from "@/features/overview/api";
import { steps } from "@/features/overview/first";
import { useSessionStore } from "@/stores/session";
import { useStatusStore } from "@/stores/status";
import { capital } from "@/utils/words";

// The first day: what there is to do, in order. All that is done or on its way is in colour, and so is what comes next,
// which has the button for it.
const props = defineProps<{ overview: Overview; systems: System[] }>();

const session = useSessionStore();
const status = useStatusStore();
const { loaders, busy, get } = useLoaders();

const all = computed(() => steps({ ...props, status: status.status, loaders: loaders.value }));
const next = computed(() => all.value.findIndex(({ state }) => state === "open"));
</script>

<template>
  <ol class="nb-first">
    <li
      v-for="({ icon, colour, title, about, far, state, deed }, i) in all"
      :key="title"
      :class="{ 'nb-first-lit': state !== 'open' || i === next }"
    >
      <BasePicture :icon="icon" :colour="colour" :waiting="state === 'open' && i !== next" size="xl">
        <BaseMark v-if="state === 'done'" icon="check-lg" />
      </BasePicture>
      <div>
        <h2>{{ title }}<span v-if="state === 'done'" class="visually-hidden">(done)</span></h2>
        <p>
          {{ about }} {{ far }}
          <template v-if="i === next && !session.can(deed.by)">{{ capital(ROLES[deed.by].one) }} does this.</template>
        </p>
      </div>
      <template v-if="i === next && session.can(deed.by)">
        <RouterLink v-if="deed.to" class="btn btn-primary" :to="deed.to">{{ deed.words }}</RouterLink>
        <button v-else type="button" class="btn btn-primary" :disabled="busy" @click="get">
          {{ deed.words }}
        </button>
      </template>
    </li>
  </ol>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { useNow } from "@/composables/useNow";
import { pictureOf, readBy } from "@/content/formats";
import type { TemplateInList } from "@/features/templates/api";
import { uses } from "@/features/templates/words";
import { pageOf } from "@/utils/pages";
import { paint } from "@/utils/paint";
import { ago } from "@/utils/time";

// An answer file in the list: how it begins, small, and who reads it.
const props = defineProps<{ template: TemplateInList }>();

const CUT_AT = 80; // where the server ends a line that goes on
const lines = computed(() => paint(props.template.beginning, props.template.format, CUT_AT));
const now = useNow();
const changed = computed(() => ago(new Date(props.template.updated_at), now.value));
</script>

<template>
  <li class="card nb-doc">
    <div class="nb-doc-page" aria-hidden="true">
      <div v-for="(line, i) in lines" :key="i">
        <span v-for="(piece, j) in line" :key="j" :class="`nb-code-${piece.kind}`">{{ piece.words }}</span>
      </div>
    </div>
    <div class="nb-doc-words">
      <SystemPicture :system="pictureOf(template.format, template.system)" size="sm" />
      <h2>
        <RouterLink class="stretched-link" :to="pageOf('template', template)">
          {{ template.name }}
        </RouterLink>
      </h2>
      {{ readBy(template.format, template.system) }}
      <b>{{ uses(template) }}</b>
      <BaseChip v-if="template.as_it_came">As it came</BaseChip>
      <BaseChip v-else tone="primary">
        <span
          >Yours<span class="nb-doc-when">, changed {{ changed }}</span></span
        >
      </BaseChip>
    </div>
  </li>
</template>

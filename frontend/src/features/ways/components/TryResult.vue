<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseNote from "@/components/BaseNote.vue";
import BaseSteps from "@/components/BaseSteps.vue";
import type { Trial } from "@/features/ways/composables/useWay";
import { apart } from "@/features/ways/words";

// What came of trying a way: each step, and what that comes to. Once something on the page is changed, that is of before.
const props = defineProps<{ trial: Trial }>();

const STATES = { passed: "done", failed: "bad", not_reached: "todo" } as const;
const shown = computed(() => props.trial.shows.value);
const steps = computed(() =>
  (shown.value?.steps ?? []).map((step) => ({
    words: step.title,
    state: STATES[step.state],
    more: step.detail,
    apart: apart(step),
  })),
);
</script>

<template>
  <div v-if="shown || trial.error.value" class="nb-form">
    <BaseNote v-if="trial.error.value" tone="danger" role="alert">{{ trial.error.value }}</BaseNote>
    <template v-else-if="shown">
      <BaseSteps :steps="steps">
        <template #default="{ step: { apart: words } }">
          {{ words[0] }}<code v-if="words[1]">{{ words[1] }}</code
          >{{ words[2] }}
        </template>
      </BaseSteps>
      <div role="status">
        <BaseNote v-if="shown.old" icon="pencil">Something on this page has changed since. Try it again.</BaseNote>
        <BaseNote
          v-else-if="shown.says"
          :tone="shown.good ? 'success' : 'warning'"
          :icon="shown.good ? 'check-circle-fill' : undefined"
        >
          {{ shown.says }}
        </BaseNote>
      </div>
    </template>
  </div>
</template>

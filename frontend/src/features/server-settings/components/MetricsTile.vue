<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import { useNow } from "@/composables/useNow";
import type { General } from "@/features/server-settings/api";
import { ago } from "@/utils/time";

const props = defineProps<{ metrics: General["metrics"] }>();
const emit = defineEmits<{ make: []; drop: [] }>();

const now = useNow();
const made = computed(() => (props.metrics.made_at ? `Made ${ago(new Date(props.metrics.made_at), now.value)}` : ""));
</script>

<template>
  <BaseTile title="Metrics">
    <template #note><code>/metrics</code>, for Prometheus</template>
    <ul class="nb-rows nb-rows-tight">
      <BaseRow :name="metrics.token ? 'It needs a token' : 'Anybody who reaches this server can read them'">
        <template #picture><BasePicture icon="speedometer2" size="sm" /></template>
        <template v-if="metrics.fixed"
          >Set by <code>{{ metrics.fixed }}</code> where this server starts</template
        >
        <template v-else-if="metrics.token">{{ made }}</template>
        <template v-else>They say how many machines there are, and what they asked for</template>
      </BaseRow>
    </ul>
    <div v-if="!metrics.fixed" class="nb-acts">
      <button type="button" class="btn btn-sm btn-soft" @click="emit('make')">
        {{ metrics.token ? "Make a new one…" : "Ask for a token…" }}
      </button>
      <button v-if="metrics.token" type="button" class="btn btn-sm btn-soft" @click="emit('drop')">
        Do without one…
      </button>
    </div>
  </BaseTile>
</template>

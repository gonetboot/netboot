<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import { useNow } from "@/composables/useNow";
import type { General } from "@/features/server-settings/api";
import { listensAt } from "@/utils/addresses";
import { when } from "@/utils/time";

const props = defineProps<{ server: General["server"] }>();
const now = useNow();

const listens = computed(() => listensAt(props.server.address));
</script>

<template>
  <BaseTile title="What it is running on">
    <dl class="nb-facts">
      <dt>Version</dt>
      <dd>{{ server.version }}</dd>
      <dt>Started</dt>
      <dd>{{ when(new Date(server.started_at), now) }}</dd>
      <dt>Pages</dt>
      <dd>
        Port {{ listens.port }}<small v-if="listens.only">{{ ` at ${listens.only} only` }}</small>
      </dd>
      <dt>Database</dt>
      <dd>
        {{ server.engine }}<small>{{ ` ${server.database}` }}</small>
      </dd>
      <dt>Files</dt>
      <dd>
        <code>{{ server.files }}</code>
      </dd>
      <dt>Images</dt>
      <dd>
        <code>{{ server.images }}</code>
      </dd>
    </dl>
    <p class="form-text">
      These are read when the server starts, because it needs them before it can read anything else.
    </p>
  </BaseTile>
</template>

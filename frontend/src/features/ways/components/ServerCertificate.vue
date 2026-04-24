<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import CopyButton from "@/components/CopyButton.vue";
import type { Certificate } from "@/features/ways/api";
import { shortDate } from "@/utils/time";

// What the provider knows this server by.
const props = defineProps<{ certificate: Certificate }>();
const emit = defineEmits<{ make: [] }>();

const year = (at: string): string => shortDate(new Date(at), new Date(0)); // it always says which
// The beginning and the end are what somebody compares.
const print = computed(() => {
  const parts = props.certificate.sha256.split(":");
  return `${parts.slice(0, 5).join(":")}:…:${parts.at(-1)}`;
});
</script>

<template>
  <BaseTile title="This server’s certificate">
    <dl class="nb-facts">
      <dt>Made</dt>
      <dd>{{ year(certificate.from) }}</dd>
      <dt>Good until</dt>
      <dd>{{ year(certificate.until) }}</dd>
      <dt>SHA-256</dt>
      <dd>
        <code :title="certificate.sha256">{{ print }}</code>
      </dd>
    </dl>
    <div class="nb-acts">
      <CopyButton named small :value="certificate.pem" />
      <button type="button" class="btn btn-sm btn-soft" @click="emit('make')">Make a new key…</button>
    </div>
  </BaseTile>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import { useNow } from "@/composables/useNow";
import type { Https } from "@/features/server-settings/api";
import { httpsAt, isHere } from "@/features/server-settings/https";
import { shortDate } from "@/utils/time";
import { count, some } from "@/utils/words";

// Whether these pages come over HTTPS as well, and with which certificate.
const props = defineProps<{ https: Https }>();
const emit = defineEmits<{ change: []; off: [] }>();

const now = useNow();
const on = computed(() => props.https.settings.https_enabled === "true");
const row = computed(() => {
  if (props.https.status === "listening")
    return {
      name: `At port ${props.https.port}`,
      says:
        props.https.settings.https_redirect === "true"
          ? "Browsers that come over plain HTTP are sent there"
          : "Browsers can still come over plain HTTP too",
    };
  if (on.value) return { name: "It is not running", says: "These pages are there over plain HTTP only" };
  if (location.protocol === "https:")
    return { name: "A proxy has it", says: "This page came through one. Netboot itself has plain HTTP" };
  return { name: "Off", says: "Passwords that are typed into these pages can be read on their way" };
});

const until = computed(() => shortDate(new Date(props.https.certificate?.until ?? 0), new Date(0))); // with its year
// A month is enough to get another one, for whoever has to ask for it.
const left = computed(() => {
  const days = Math.floor((Date.parse(props.https.certificate?.until ?? "") - now.value.getTime()) / 86_400_000);
  if (days < 0) return "It has run out";
  return days < 30 ? `Only ${count(days, "more day")}` : "";
});
</script>

<template>
  <BaseTile title="HTTPS">
    <template #note>For these pages</template>
    <ul class="nb-rows nb-rows-tight">
      <BaseRow :name="row.name">
        <template #picture><BasePicture :icon="https.status === 'listening' ? 'lock' : 'unlock'" size="sm" /></template>
        {{ row.says }}
      </BaseRow>
    </ul>
    <dl v-if="on && https.certificate" class="nb-facts">
      <dt>Certificate</dt>
      <dd>
        <template v-if="https.certificate.issuer">{{ https.certificate.issuer }}</template>
        <template v-else>Made by Netboot<small> Browsers ask once whether to trust it</small></template>
      </dd>
      <dt>For</dt>
      <dd :title="https.certificate.names.join(', ')">{{ some(https.certificate.names) }}</dd>
      <dt>Good until</dt>
      <dd>
        {{ until }}<small v-if="left" class="text-danger">{{ ` ${left}` }}</small>
      </dd>
    </dl>
    <div class="nb-acts">
      <a
        v-if="https.status === 'listening' && !isHere(https)"
        class="btn btn-sm btn-primary"
        :href="httpsAt(https.port) + '/settings/general'"
        >Open this page there</a
      >
      <button type="button" class="btn btn-sm btn-soft" @click="emit('change')">
        {{ on ? "Change…" : "Turn on…" }}
      </button>
      <button v-if="on" type="button" class="btn btn-sm btn-soft" @click="emit('off')">Turn off…</button>
    </div>
  </BaseTile>
</template>

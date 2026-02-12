<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { NetworkSettings } from "@/api/types";

// What machines on a network are told, in short or all of it.
const props = defineProps<{ network: NetworkSettings; all?: boolean }>();

const range = computed(() => {
  const { range_from: from, range_to: to } = props.network;
  const upTo = from.lastIndexOf(".");
  return from && `${from} to ${to.startsWith(from.slice(0, upTo + 1)) ? to.slice(upTo) : to}`;
});
</script>

<template>
  <dl class="nb-facts">
    <dt>Addresses</dt>
    <dd>{{ network.subnet }}</dd>
    <dt>Gateway</dt>
    <dd v-if="network.gateway">{{ network.gateway }}</dd>
    <dd v-else class="text-body-secondary">None</dd>
    <template v-if="all && network.name_servers.length">
      <dt>Name servers</dt>
      <dd>{{ network.name_servers.join(", ") }}</dd>
    </template>
    <template v-if="all && network.domain">
      <dt>Domain</dt>
      <dd>{{ network.domain }}</dd>
    </template>
    <dt>Gives out</dt>
    <dd v-if="range">{{ range }}</dd>
    <dd v-else class="text-body-secondary">None from here</dd>
    <template v-if="network.mtu">
      <dt>MTU</dt>
      <dd>{{ network.mtu }}</dd>
    </template>
  </dl>
</template>

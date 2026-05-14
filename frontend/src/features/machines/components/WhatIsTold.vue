<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseTile from "@/components/BaseTile.vue";
import type { Told } from "@/features/machines/api";
import { valueOf, WHO } from "@/features/machines/words";
import { capital } from "@/utils/words";

// What the answer file of a machine is told, and who has the last word on each.
defineProps<{ told: Told[] }>();
</script>

<template>
  <BaseTile title="What its answer file is told" note="Besides its name and its address">
    <ul class="nb-told">
      <li v-for="one in told" :key="one.name">
        <code>{{ one.name }}</code>
        <b>{{ valueOf(one) }}</b>
        {{ capital(WHO[one.from]) }}
      </li>
    </ul>
  </BaseTile>
</template>

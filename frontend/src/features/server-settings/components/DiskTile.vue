<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import type { Disk } from "@/features/server-settings/api";
import { amount } from "@/utils/bytes";

// How full the disk is that the systems are on, and what of that they take.
const props = defineProps<{ disk: Disk }>();

const parts = computed(() => {
  const { all, free, media } = props.disk;
  const others = Math.max(all - free - media, 0);
  return [
    { look: "nb-spot-machine", bytes: media, words: "media", heard: "of media" },
    { look: "nb-spot-own", bytes: others, words: "everything else on it", heard: "of other files" },
    { look: "", bytes: free, words: "free", heard: "free" },
  ];
});
const label = computed(() => parts.value.map(({ bytes, heard }) => `${amount(bytes)} ${heard}`).join(", "));
</script>

<template>
  <BaseTile title="This server’s disk" :note="`${amount(disk.free)} free of ${amount(disk.all)}`">
    <div class="nb-disk" role="img" :aria-label="label">
      <i
        v-for="part in parts.filter(({ bytes }) => bytes)"
        :key="part.words"
        class="nb-spot"
        :class="part.look"
        :style="{ '--nb-part': part.bytes / disk.all }"
      ></i>
    </div>
    <ul class="nb-map-key">
      <li v-for="part in parts" :key="part.words">
        <i class="nb-spot" :class="part.look"></i>
        <b>{{ amount(part.bytes) }}</b> {{ part.words }}
      </li>
    </ul>
  </BaseTile>
</template>

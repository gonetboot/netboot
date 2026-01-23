<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { Tone } from "@/content/states";

// A mark at the corner of a picture, for what is to be seen at once.
defineProps<{ icon: string; tone?: Tone }>();
</script>

<template>
  <span class="nb-mark" :class="tone && `nb-mark-${tone}`"><i class="bi" :class="`bi-${icon}`"></i></span>
</template>

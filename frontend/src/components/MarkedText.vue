<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { marked } from "@/utils/search";

// A text that was found, with what was looked for marked in it.
const props = defineProps<{ text: string; words: string }>();
const pieces = computed(() => marked(props.text, props.words));
</script>

<template>
  {{ pieces[0] }}<mark v-if="pieces[1]">{{ pieces[1] }}</mark
  >{{ pieces[2] }}
</template>

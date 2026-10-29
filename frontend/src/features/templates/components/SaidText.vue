<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { VARIABLES } from "@/content/variables";
import { asking, type Asked } from "@/features/templates/asked";

// What is said about something in a file. A value of a machine that it names can be pressed, to see what each of them has.
const props = defineProps<{ words: string }>();
const emit = defineEmits<{ ask: [about: Asked] }>();

const bits = computed(() =>
  props.words.split(/(`[^`]+`|\b[a-z]+(?:_[a-z]+)+\b)/).map((bit) => {
    const words = bit.replaceAll("`", "");
    return { words, kind: words in VARIABLES ? "name" : bit === words ? "words" : "code" };
  }),
);
</script>

<template>
  <template v-for="({ words: bit, kind }, i) in bits" :key="i"
    ><button v-if="kind === 'name'" type="button" class="nb-named" @click="emit('ask', asking($event, bit))">
      {{ bit }}</button
    ><code v-else-if="kind === 'code'">{{ bit }}</code
    ><template v-else>{{ bit }}</template></template
  >
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { Trial } from "@/features/ways/composables/useWay";

// It is not disabled while it goes on: a browser takes the keyboard away from a button that is. Another press does nothing.
defineProps<{ trial: Trial }>();
const emit = defineEmits<{ go: [] }>();
</script>

<template>
  <div class="nb-acts">
    <button type="button" class="btn" :class="trial.shows.value ? 'btn-soft' : 'btn-primary'" @click="emit('go')">
      {{ trial.busy.value ? "Trying it…" : trial.shows.value ? "Try again" : "Try it" }}
    </button>
  </div>
</template>

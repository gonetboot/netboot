<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { Problem } from "@/features/templates/api";

// Something that is wrong in a file, where it is. What puts it right is a button at its end.
defineProps<{ problem: Problem }>();
</script>

<template>
  <div class="nb-wrong">
    <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
    <p>
      <b>{{ problem.title }}.</b> {{ problem.more }}
    </p>
    <slot />
  </div>
</template>

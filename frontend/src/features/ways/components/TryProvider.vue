<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseTile from "@/components/BaseTile.vue";
import TryButton from "@/features/ways/components/TryButton.vue";
import TryResult from "@/features/ways/components/TryResult.vue";
import type { Trial } from "@/features/ways/composables/useWay";

// Tries a provider that people are sent to, without sending anybody there.
defineProps<{ trial: Trial }>();
</script>

<template>
  <BaseTile title="Try it" note="With what is on this page, saved or not">
    <div class="nb-form">
      <TryResult :trial="trial" />
      <p v-if="!trial.shows.value && !trial.error.value" class="text-body-secondary">
        Netboot asks your provider whether it is there, and how people are sent to it. Nobody is signed in.
      </p>
      <TryButton :trial="trial" @go="trial.run()" />
    </div>
  </BaseTile>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseTile from "@/components/BaseTile.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { System } from "@/features/media/api";
import ComingBar from "@/features/media/components/ComingBar.vue";
import { howFar, howLong, percentOf } from "@/features/media/words";
import { useUploadsStore } from "@/stores/uploads";

// A system that is on its way. Its picture fills up as it comes, and whoever may can stop it.
defineProps<{ system: System; may?: boolean }>();
defineEmits<{ stop: [] }>();

const uploads = useUploadsStore();
</script>

<template>
  <BaseTile class="nb-now">
    <div class="nb-system">
      <SystemPicture :system="system.icon" :percent="percentOf(system) ?? 0" />
      <div class="nb-system-words">
        <h2>{{ system.name }}</h2>
        {{ howFar(system) }}<b>{{ howLong(system) }}</b>
      </div>
      <button
        v-if="may"
        type="button"
        class="btn btn-sm btn-soft btn-round"
        :aria-label="`Stop getting ${system.name}`"
        title="Stop it"
        @click="$emit('stop')"
      >
        <i class="bi bi-x-lg" aria-hidden="true"></i>
      </button>
    </div>
    <ComingBar :name="system.name" :percent="percentOf(system)" />
    <p v-if="uploads.going.has(system.id)" class="form-text">Keep this tab open until it is all there.</p>
  </BaseTile>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";

import FieldLine from "@/components/FieldLine.vue";
import { amount } from "@/utils/bytes";

// An image on this computer: dropped here, or chosen. The window takes what is dropped beside this (over: somebody holds one
// over it).
defineProps<{ over?: boolean; help?: string; wrong?: string }>();
const file = defineModel<File | null>({ required: true });

const id = useId();

function choose(event: Event): void {
  const chosen = (event.target as HTMLInputElement).files?.[0];
  if (chosen) file.value = chosen;
}
</script>

<template>
  <div>
    <label class="nb-drop" :class="{ 'nb-drop-over': over }">
      <i class="bi" :class="file ? 'bi-disc' : 'bi-cloud-upload'" aria-hidden="true"></i>
      <template v-if="file">
        <b>{{ file.name }}</b>
        <span>{{ amount(file.size) }}, or <span class="nb-link">choose another one</span></span>
      </template>
      <template v-else>
        <b>Drop the ISO here</b>
        <span>or <span class="nb-link">choose it on this computer</span></span>
      </template>
      <input
        type="file"
        accept=".iso,.img"
        :aria-invalid="wrong ? true : undefined"
        :aria-describedby="wrong || help ? id : undefined"
        @change="choose"
      />
    </label>
    <FieldLine v-if="wrong || help" :id="id" :wrong="wrong" :help="help" />
  </div>
</template>

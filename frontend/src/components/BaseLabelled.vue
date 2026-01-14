<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useId } from "vue";

// What every field has around it: its name above, and beneath what is wrong with it, or else what to know. The field goes
// into the slot, with the id that the name is for and that of the line beneath.
const props = defineProps<{ label: string; optional?: string; help?: string; wrong?: string }>();

const id = useId();
const more = computed(() => props.wrong || props.help);
</script>

<template>
  <div>
    <label class="form-label" :for="id">
      {{ label }}<small v-if="optional">{{ ` ${optional}` }}</small>
    </label>
    <slot :id="id" :more="more ? `${id}-more` : undefined" />
    <div v-if="more" :id="`${id}-more`" :class="wrong ? 'invalid-feedback' : 'form-text'">{{ more }}</div>
  </div>
</template>

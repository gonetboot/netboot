<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useId, useSlots } from "vue";

import FieldLine from "@/components/FieldLine.vue";

// What every field has around it: its name above, and a line beneath. The field goes into the slot, with the id that the
// name is for and that of the line. What to know can be words (help), or a slot of that name where it has a link in it.
const props = defineProps<{ label: string; optional?: string; help?: string; wrong?: string; fixed?: string }>();

const id = useId();
const slots = useSlots();
const line = computed(() => (props.wrong || props.fixed || props.help || slots.help ? `${id}-line` : undefined));
</script>

<template>
  <div>
    <label class="form-label" :for="id">
      {{ label }}<small v-if="optional">{{ ` ${optional}` }}</small>
    </label>
    <slot :id="id" :line="line" />
    <FieldLine v-if="line" :id="line" :wrong="wrong" :fixed="fixed">
      <slot name="help">{{ help }}</slot>
    </FieldLine>
  </div>
</template>

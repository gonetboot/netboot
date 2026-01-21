<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseLabelled from "@/components/BaseLabelled.vue";
import CopyButton from "@/components/CopyButton.vue";

// Something to take along, with a button that copies it.
defineProps<{ label: string; value: string; help?: string }>();
</script>

<template>
  <BaseLabelled v-slot="{ id, line }" :label="label" :help="help">
    <div class="nb-copy">
      <input
        :id="id"
        class="form-control nb-mono"
        :value="value"
        readonly
        :aria-describedby="line"
        @focus="($event.target as HTMLInputElement).select()"
      />
      <CopyButton :value="value" />
    </div>
  </BaseLabelled>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLabelled from "@/components/BaseLabelled.vue";
import CopyButton from "@/components/CopyButton.vue";
import { passphrase } from "@/utils/passphrase";

// A password that an admin chooses for somebody and has to tell them, so it can be read here, and copied. One is made up
// to begin with.
defineProps<{ label: string; help: string; wrong?: string }>();
const password = defineModel<string>({ required: true });
onMounted(() => (password.value ||= passphrase()));
</script>

<template>
  <BaseLabelled v-slot="{ id, more }" :label="label" :help="help" :wrong="wrong">
    <div class="nb-copy">
      <input
        :id="id"
        v-model="password"
        type="text"
        class="form-control"
        :class="{ 'is-invalid': wrong }"
        autocomplete="off"
        autocapitalize="none"
        spellcheck="false"
        :aria-invalid="wrong ? true : undefined"
        :aria-describedby="more"
      />
      <CopyButton :value="password" />
    </div>
  </BaseLabelled>
</template>

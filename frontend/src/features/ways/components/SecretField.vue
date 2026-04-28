<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseLabelled from "@/components/BaseLabelled.vue";

// A password that this server shows somebody else. Nobody is shown it again once it is saved, so the field is empty then,
// and what is typed takes the place of what is saved. It is null while it is to stay, and empty when there is to be none.
const props = defineProps<{ label: string; saved?: boolean; help: string; wrong?: string; fixed?: string }>();
const secret = defineModel<string | null>({ required: true });

const goes = computed(() => secret.value === "");
const hint = computed(() => {
  if (!props.saved || props.fixed) return undefined;
  if (goes.value) return "It goes when you save";
  return props.wrong ? undefined : "Saved. Leave it empty to keep it"; // what is refused cannot be kept
});
const type = (words: string): void => void (secret.value = words || null);
const turn = (): void => void (secret.value = goes.value ? null : "");
const turns = computed(() => (goes.value ? "Keep it" : "Take it away"));
</script>

<template>
  <div>
    <BaseLabelled :label="label" :wrong="wrong" :fixed="fixed">
      <template #default="{ id, line }">
        <input
          :id="id"
          :value="secret ?? ''"
          type="password"
          class="form-control"
          :class="{ 'is-invalid': wrong }"
          autocomplete="new-password"
          :placeholder="hint"
          :disabled="!!fixed"
          :aria-invalid="wrong ? true : undefined"
          :aria-describedby="line"
          @input="type(($event.target as HTMLInputElement).value)"
        />
      </template>
      <template #help>
        {{ help }}
        <button v-if="saved" type="button" class="nb-link" @click="turn">{{ turns }}</button>
      </template>
    </BaseLabelled>
    <p v-if="wrong && saved && !fixed" class="form-text">
      <button type="button" class="nb-link" @click="turn">{{ turns }}</button>
    </p>
  </div>
</template>

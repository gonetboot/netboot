<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";

import BaseLabelled from "@/components/BaseLabelled.vue";

// A password that this server shows somebody else, or that machines are given. Nobody is shown it again once it is saved, so
// the field is empty then, and what is typed takes the place of what is saved. It is null while it is to stay, and empty when
// there is to be none. To the browser it is no password: see nb-secret.
const props = defineProps<{ label: string; saved?: boolean; help: string; wrong?: string }>();
const secret = defineModel<string | null>({ required: true });

const shown = ref(false);
watch(secret, (now) => {
  if (!now) shown.value = false; // the next one is not for everybody to read
});
const goes = computed(() => secret.value === "");
const hint = computed(() => {
  if (!props.saved) return undefined;
  if (goes.value) return "It goes when you save";
  return props.wrong ? undefined : "Saved. Leave it empty to keep it"; // what is refused cannot be kept
});
const type = (words: string): void => void (secret.value = words || null);
const turn = (): void => void (secret.value = goes.value ? null : "");
const turns = computed(() => (goes.value ? "Keep it" : "Take it away"));
</script>

<template>
  <div>
    <BaseLabelled :label="label" :wrong="wrong">
      <template #default="{ id, line }">
        <input
          :id="id"
          :value="secret ?? ''"
          type="text"
          class="form-control"
          :class="{ 'is-invalid': wrong, 'nb-secret': !shown }"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
          :placeholder="hint"
          :aria-invalid="wrong ? true : undefined"
          :aria-describedby="line"
          @input="type(($event.target as HTMLInputElement).value)"
        />
      </template>
      <template #help>
        {{ help }}
        <button v-if="secret" type="button" class="nb-link" @click="shown = !shown">
          {{ shown ? "Hide it" : "Show it" }}
        </button>
        <button v-if="saved" type="button" class="nb-link" @click="turn">{{ turns }}</button>
      </template>
    </BaseLabelled>
    <p v-if="wrong && saved" class="form-text">
      <button type="button" class="nb-link" @click="turn">{{ turns }}</button>
    </p>
  </div>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId } from "vue";

import { ApiError, errorMessage } from "@/api/http";
import type { Field, Snippet } from "@/features/templates/api";
import { asking, type Asked } from "@/features/templates/asked";
import NamesField from "@/features/templates/components/NamesField.vue";
import OwnField from "@/features/templates/components/OwnField.vue";
import SnippetsField from "@/features/templates/components/SnippetsField.vue";
import { readOwn } from "@/features/templates/own";

// One answer of a setting: its name, and a field that has what the file says (value). What somebody writes goes into the
// file at once (put). It stays as they wrote it for as long as they are in the field, or when it cannot be an answer.
const props = defineProps<{
  field: Field;
  name: string;
  value?: string; // nothing where the file does not say it, or not in a way that could be chosen here
  put: (value: string) => Promise<void>;
  who: (variable: string) => string; // which machines have their own, in words
  snippets: Snippet[]; // to choose from
}>();
const emit = defineEmits<{ ask: [about: Asked] }>();

const id = useId();
const written = ref<string>();
const wrong = ref("");
const inIt = ref(false);
let going = 0;

function settle(): void {
  if (!going && !inIt.value && !wrong.value) written.value = undefined;
}
async function write(value: string): Promise<void> {
  written.value = value;
  wrong.value = value.trim() || props.field.optional ? "" : "This cannot be empty.";
  if (wrong.value) return;
  going++;
  try {
    await props.put(value);
  } catch (e) {
    const why = e instanceof ApiError ? e.fields[props.field.name] : undefined;
    if (written.value === value) wrong.value = why ?? errorMessage(e);
  }
  going--;
  settle();
}
function leave(event: FocusEvent): void {
  inIt.value = (event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null);
  settle();
}
const now = computed({ get: () => written.value ?? props.value ?? "", set: write });
const known = computed(() => (written.value ?? props.value) !== undefined);
const on = computed({ get: () => now.value === "true", set: (yes) => (now.value = String(yes)) });

// What a file has can be something that nobody would choose, and then that is one more to choose from.
const options = computed(() => {
  const { options: all } = props.field;
  const has = all.some(({ value }) => value === now.value);
  return has ? all : [...all, { value: now.value, name: now.value || "Nothing", says: "" }];
});

const own = computed(() => (props.field.type === "text" ? props.field.own : null));
const its = computed(() => (own.value && readOwn(own.value, now.value).own ? props.who(own.value.variable) : ""));
const says = computed(() => props.field.help || (options.value.find(({ value }) => value === now.value)?.says ?? ""));
const line = computed(() => (wrong.value || says.value ? `${id}-line` : undefined));
</script>

<template>
  <div
    class="nb-setting-row"
    :class="{ 'nb-setting-whole': field.type === 'snippets', 'nb-setting-short': known && field.type === 'boolean' }"
    @focusin="inIt = true"
    @focusout="leave"
  >
    <span class="nb-setting-name">
      <label :for="field.type === 'snippets' ? undefined : id">{{ name }}</label>
      <slot />
    </span>
    <div v-if="!known" class="nb-setting-says">
      As it stands in the file
      <button :id="id" type="button" class="btn btn-sm btn-soft" @click="write(field.default)">Choose it here</button>
    </div>
    <div v-else-if="field.type === 'boolean'" class="form-check form-switch">
      <input :id="id" v-model="on" type="checkbox" role="switch" class="form-check-input" />
    </div>
    <div v-else>
      <SnippetsField
        v-if="field.type === 'snippets'"
        v-model="now"
        :label="name"
        :snippets="snippets"
        :wrong="!!wrong"
        :line="line"
        @ask="(about) => emit('ask', about)"
      />
      <NamesField
        v-else-if="field.type === 'words' || field.type === 'arguments'"
        :id="id"
        v-model="now"
        :label="name"
        :commas="field.type === 'arguments'"
        :wrong="!!wrong"
        :line="line"
      />
      <select
        v-else-if="field.type === 'choice'"
        :id="id"
        v-model="now"
        class="form-select"
        :class="{ 'is-invalid': wrong }"
        :aria-describedby="line"
      >
        <option v-for="option in options" :key="option.value" :value="option.value">{{ option.name }}</option>
      </select>
      <OwnField
        v-else-if="own"
        :id="id"
        v-model="now"
        :label="name"
        :own="own"
        :empty="field.empty"
        :wrong="!!wrong"
        :line="line"
      />
      <div v-else class="nb-with-unit">
        <input
          :id="id"
          v-model="now"
          type="text"
          class="form-control"
          :class="{ 'is-invalid': wrong }"
          :placeholder="field.empty"
          :aria-invalid="wrong ? true : undefined"
          :aria-describedby="line"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
        />
        <span v-if="field.unit">{{ field.unit }}</span>
      </div>
      <small v-if="wrong" :id="line" class="nb-setting-wrong" role="alert">{{ wrong }}</small>
      <template v-else>
        <button v-if="its" type="button" class="nb-setting-who" @click="emit('ask', asking($event, own!.variable))">
          {{ its }}
        </button>
        <small v-if="says" :id="line">{{ says }}</small>
      </template>
    </div>
  </div>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from "vue";

import AreaField from "@/components/AreaField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import { about, readKeys } from "@/features/install-defaults/keys";
import { count, listed } from "@/utils/words";

// One or several public keys, pasted. They are read here, so that one of which the end is missing is found before
// anybody relies on it, and the private half of one never leaves this browser.
const props = defineProps<{ here: string }>();
const emit = defineEmits<{ close: []; add: [lines: string] }>();

const formId = useId();
const field = useTemplateRef("field");
const text = ref("");
const keys = computed(() => readKeys(text.value));

// Those that are not here yet, each once.
const fresh = computed(() => {
  const known = new Set(readKeys(props.here).map(({ key }) => key));
  return keys.value.filter(({ key }) => key && !known.has(key) && known.add(key));
});
const isPrivate = computed(() => text.value.includes("PRIVATE KEY"));
const wrong = computed(() => {
  if (isPrivate.value)
    return "This is a private key, which nobody else may ever have. The public one is in the file that ends in .pub.";
  const none = keys.value.find(({ kind }) => !kind)?.line;
  if (none)
    return `“${none.length > 30 ? `${none.slice(0, 29)}…` : none}” is no public key, or its end is missing. Each is one line, which begins with its kind, such as ssh-ed25519.`;
  if (keys.value.length && !fresh.value.length)
    return keys.value.length === 1 ? "This key is there already." : "These keys are there already.";
  return "";
});
const says = computed(() => {
  if (wrong.value || !fresh.value.length) return "";
  const known = keys.value.length - fresh.value.length;
  const more = known ? ` ${count(known, "more is", "more are")} there already.` : "";
  if (fresh.value.length === 1) return about(fresh.value[0]!) + more;
  return `${fresh.value.length} keys: ${listed(fresh.value.map(({ name }) => name || "one without a name"))}.${more}`;
});

// Whoever is still writing is not told that it is wrong.
const pressed = ref(false);
watch(text, () => (pressed.value = false));
function submit(): void {
  if (keys.value.length && !wrong.value) return emit("add", fresh.value.map(({ line }) => line).join("\n"));
  pressed.value = true;
  field.value?.focus();
}
</script>

<template>
  <BaseWindow title="Add a key" lead="The public half: the file that ends in .pub." @close="emit('close')">
    <form :id="formId" class="nb-form" novalidate @submit.prevent="submit">
      <AreaField
        ref="field"
        v-model="text"
        label="SSH public key"
        rows="4"
        mono
        autofocus
        help="Several at once is fine, one to a line."
        :wrong="pressed || isPrivate ? wrong : ''"
      />
      <div role="status">
        <BaseNote v-if="says" tone="success" icon="check-circle-fill">{{ says }}</BaseNote>
      </div>
    </form>
    <template #foot>
      <button type="button" class="btn btn-soft" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn btn-primary" :form="formId">
        {{ fresh.length > 1 ? "Add them" : "Add it" }}
      </button>
    </template>
  </BaseWindow>
</template>

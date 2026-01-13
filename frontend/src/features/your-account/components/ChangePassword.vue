<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref, useId, useTemplateRef } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import NewPassword from "@/components/NewPassword.vue";
import { useAction } from "@/composables/useAction";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";

const emit = defineEmits<{ close: []; changed: [] }>();

const session = useSessionStore();
const toasts = useToastsStore();
const formId = useId();

const current = ref("");
const password = ref("");
const first = useTemplateRef("first");
const twice = useTemplateRef("twice");

const { run, busy, error, fields } = useAction(async () => {
  await session.changePassword(current.value, password.value);
  toasts.done("Your password is changed.", "Every other place is signed out.");
  emit("changed");
  emit("close");
});

function submit(): void {
  if (!current.value) first.value?.focus();
  else if (twice.value?.check()) void run();
}
</script>

<template>
  <BaseWindow
    title="Change your password"
    lead="Your other sessions end, and your API tokens stop working. This browser stays signed in."
    @close="emit('close')"
  >
    <form :id="formId" class="nb-form" novalidate @submit.prevent="submit">
      <BaseNote v-if="error && !Object.keys(fields).length" tone="danger" role="alert">{{ error }}</BaseNote>
      <input type="text" autocomplete="username" :value="session.me?.username" hidden readonly />
      <BaseField
        ref="first"
        v-model="current"
        label="Current password"
        type="password"
        autocomplete="current-password"
        autofocus
        :wrong="fields.current"
      />
      <NewPassword
        ref="twice"
        v-model="password"
        label="New password"
        help="At least 12 characters. A few words are easier to remember than a riddle."
        :wrong="fields.password"
      />
    </form>
    <template #foot>
      <button type="button" class="btn btn-soft" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn btn-primary" :form="formId" :disabled="busy || twice?.wrong">
        Change password
      </button>
    </template>
  </BaseWindow>
</template>

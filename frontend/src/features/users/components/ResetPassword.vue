<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref, useId } from "vue";

import BaseNote from "@/components/BaseNote.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import { useAction } from "@/composables/useAction";
import { resetPassword, type User } from "@/features/users/api";
import GivenPassword from "@/features/users/components/GivenPassword.vue";
import { useToastsStore } from "@/stores/toasts";

const props = defineProps<{ user: User }>();
const emit = defineEmits<{ close: []; reset: [] }>();

const toasts = useToastsStore();
const formId = useId();
const password = ref("");

const { run, busy, error, fields } = useAction(async () => {
  await resetPassword(props.user.id, password.value);
  toasts.done(`The password of ${props.user.username} is reset.`, "They choose their own when they next sign in.");
  emit("reset");
  emit("close");
});
</script>

<template>
  <BaseWindow
    :title="`Reset ${user.username}’s password`"
    :lead="`${user.username} is signed out, API tokens stop working, and a new password is asked for at the next sign-in.`"
    @close="emit('close')"
  >
    <form :id="formId" class="nb-form" novalidate @submit.prevent="run">
      <BaseNote v-if="error && !fields.password" tone="danger" role="alert">{{ error }}</BaseNote>
      <GivenPassword
        v-model="password"
        label="New password"
        help="At least 12 characters. Tell them yourself: it is not mailed to anybody."
        :wrong="fields.password"
      />
    </form>
    <template #foot>
      <button type="button" class="btn btn-soft" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn btn-primary" :form="formId" :disabled="busy">Reset it</button>
    </template>
  </BaseWindow>
</template>

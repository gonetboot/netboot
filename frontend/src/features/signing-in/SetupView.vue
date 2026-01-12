<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { nextTick, onMounted, ref, useTemplateRef } from "vue";
import { useRouter } from "vue-router";

import AppDoor from "@/components/AppDoor.vue";
import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseSteps from "@/components/BaseSteps.vue";
import NewPassword from "@/components/NewPassword.vue";
import { useAction } from "@/composables/useAction";
import { APP_NAME } from "@/content/app";
import { useSessionStore } from "@/stores/session";

const router = useRouter();
const session = useSessionStore();

const username = ref("");
const password = ref("");
const name = useTemplateRef("name");
const twice = useTemplateRef("twice");
onMounted(() => name.value?.focus());

const {
  run: make,
  busy,
  error,
  fields,
} = useAction(async () => {
  await session.setUp(username.value, password.value);
  await router.push({ name: "overview" });
});

function submit(): void {
  if (!username.value.trim()) name.value?.focus();
  else if (twice.value?.check()) void make();
}

// After the server has been started again.
const stillClosed = ref(false);
const { run: look, busy: looking } = useAction(async () => {
  stillClosed.value = false;
  await session.again();
  if (!session.setup.needed) return router.push({ name: "sign-in" }); // somebody else was here first
  stillClosed.value = !session.setup.open;
  await nextTick();
  name.value?.focus();
});
</script>

<template>
  <AppDoor
    v-if="session.setup.open"
    :title="`Set up ${APP_NAME}`"
    lead="One account, and you are in. It can do everything, and add the others."
  >
    <form class="nb-form" novalidate @submit.prevent="submit">
      <BaseNote v-if="error && !Object.keys(fields).length" tone="danger" role="alert">{{ error }}</BaseNote>
      <BaseField ref="name" v-model="username" label="Username" autocomplete="username" :wrong="fields.username" />
      <NewPassword
        ref="twice"
        v-model="password"
        label="Password"
        help="At least 12 characters. A few words are easier to remember than a riddle."
        :wrong="fields.password"
      />
      <button type="submit" class="btn btn-primary" :disabled="busy || twice?.wrong">Make the account</button>
    </form>
  </AppDoor>
  <AppDoor
    v-else
    title="Setup has closed"
    lead="It stays open for 30 minutes after the server starts, so that nobody else can claim a server left running."
  >
    <div class="nb-form">
      <BaseNote v-if="stillClosed" tone="warning" role="alert"
        >It is still closed. It opens when the server starts.</BaseNote
      >
      <BaseSteps
        :steps="[
          {
            words: 'Start the server again',
            state: 'now',
            more: 'docker compose restart netboot, or systemctl restart netboot',
          },
          { words: 'Come back to this page', state: 'todo' },
          { words: 'Make the first account', state: 'todo' },
        ]"
      />
      <button type="button" class="btn btn-primary" :disabled="looking" @click="look()">I started it again</button>
    </div>
  </AppDoor>
</template>

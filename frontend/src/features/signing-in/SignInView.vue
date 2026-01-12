<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from "vue";
import { useRoute, useRouter } from "vue-router";

import { ApiError } from "@/api/http";
import AppDoor from "@/components/AppDoor.vue";
import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseTick from "@/components/BaseTick.vue";
import { useAction } from "@/composables/useAction";
import { APP_NAME } from "@/content/app";
import { useSessionStore } from "@/stores/session";
import { next } from "@/utils/next";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();

const username = ref("");
const password = ref("");
const remember = ref(false);
const wrong = ref(false); // the password, and not something that somebody else has to put right

const name = useTemplateRef("name");
const secret = useTemplateRef("secret");
onMounted(() => name.value?.focus());

const { run, busy, error } = useAction(async () => {
  wrong.value = false;
  try {
    await session.signIn(username.value, password.value, remember.value);
  } catch (e) {
    wrong.value = e instanceof ApiError && e.status === 401;
    throw e;
  }
  await router.push(next(route.query.next));
});

async function signIn(): Promise<void> {
  if (!username.value) return name.value?.focus();
  if (!password.value) return secret.value?.focus();
  if (await run()) return;
  if (wrong.value) password.value = "";
  secret.value?.focus();
}
</script>

<template>
  <AppDoor :title="`Sign in to ${APP_NAME}`">
    <form class="nb-form" novalidate @submit.prevent="signIn">
      <BaseNote v-if="error" :tone="wrong ? 'danger' : 'warning'" role="alert">{{ error }}</BaseNote>
      <BaseField ref="name" v-model="username" label="Username" autocomplete="username" />
      <BaseField ref="secret" v-model="password" label="Password" type="password" autocomplete="current-password" />
      <BaseTick v-model="remember" label="Stay signed in" />
      <button type="submit" class="btn btn-primary" :disabled="busy">Sign in</button>
    </form>
  </AppDoor>
</template>

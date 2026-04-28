<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef } from "vue";
import { useRoute, useRouter } from "vue-router";

import { ApiError } from "@/api/http";
import AppDoor from "@/components/AppDoor.vue";
import SignInForm from "@/components/SignInForm.vue";
import { useAction } from "@/composables/useAction";
import { APP_NAME } from "@/content/app";
import { useSessionStore } from "@/stores/session";
import { next } from "@/utils/next";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const goOn = computed(() => next(route.query.next));

const username = ref("");
const password = ref("");
const remember = ref(false);
const wrong = ref(false); // the password, and not something that somebody else has to put right

const form = useTemplateRef("form");
onMounted(() => {
  form.value?.toName();
  void session.lookAgain();
});

const { run, busy, error } = useAction(async () => {
  wrong.value = false;
  try {
    await session.signIn(username.value, password.value, remember.value);
  } catch (e) {
    wrong.value = e instanceof ApiError && e.status === 401;
    throw e;
  }
  await router.push(goOn.value);
});

async function signIn(): Promise<void> {
  if (!username.value) return form.value?.toName();
  if (!password.value) return form.value?.toPassword();
  if (await run()) return;
  if (wrong.value) password.value = "";
  form.value?.toPassword();
}
</script>

<template>
  <AppDoor :title="`Sign in to ${APP_NAME}`">
    <SignInForm
      ref="form"
      v-model:username="username"
      v-model:password="password"
      v-model:remember="remember"
      :ways="session.ways"
      :says="error || session.refused"
      :wrong="wrong"
      :busy="busy"
      :next="goOn"
      @sign-in="signIn"
    />
  </AppDoor>
</template>

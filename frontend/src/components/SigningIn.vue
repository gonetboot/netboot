<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from "vue";

import { ApiError } from "@/api/http";
import SignInForm from "@/components/SignInForm.vue";
import { useAction } from "@/composables/useAction";
import { useSessionStore } from "@/stores/session";

// Signing in: what somebody fills in for that, or presses, and why it did not work.
const props = defineProps<{
  as?: string; // who it is, when that is known
  next?: string; // the page that a provider has them back at
  apart?: boolean; // a provider gets a tab of its own, because the page has to stay
  then?: () => Promise<unknown>; // what comes of it
}>();

const session = useSessionStore();
const username = ref(props.as ?? "");
const password = ref("");
const remember = ref(false);
const wrong = ref(false); // the password, and not something that somebody else has to put right

const form = useTemplateRef("form");
function begin(): void {
  if (username.value) form.value?.toPassword();
  else form.value?.toName();
}
onMounted(() => {
  begin();
  void session.lookAgain();
});
defineExpose({ begin }); // for a window, which has the keyboard itself once it is open

const { run, busy, error } = useAction(async () => {
  wrong.value = false;
  try {
    await session.signIn(username.value, password.value, remember.value);
  } catch (e) {
    wrong.value = e instanceof ApiError && e.status === 401;
    throw e;
  }
  await props.then?.();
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
  <SignInForm
    ref="form"
    v-model:username="username"
    v-model:password="password"
    v-model:remember="remember"
    :ways="session.ways"
    :says="error || session.refused"
    :wrong="wrong"
    :busy="busy"
    :next="next"
    :apart="apart"
    @sign-in="signIn"
  />
</template>

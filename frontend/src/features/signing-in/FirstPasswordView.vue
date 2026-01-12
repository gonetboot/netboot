<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from "vue";
import { useRoute, useRouter } from "vue-router";

import AppDoor from "@/components/AppDoor.vue";
import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import NewPassword from "@/components/NewPassword.vue";
import { useAction } from "@/composables/useAction";
import { useSignOut } from "@/composables/useSignOut";
import { useSessionStore } from "@/stores/session";
import { next } from "@/utils/next";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();

const given = ref("");
const password = ref("");
const first = useTemplateRef("first");
const twice = useTemplateRef("twice");
onMounted(() => first.value?.focus());

const {
  run: save,
  busy,
  error,
  fields,
} = useAction(async () => {
  await session.changePassword(given.value, password.value);
  await router.push(next(route.query.next));
});

function submit(): void {
  if (!given.value) first.value?.focus();
  else if (twice.value?.check()) void save();
}

const { signOut, leaving } = useSignOut();
</script>

<template>
  <AppDoor
    title="Choose your password"
    lead="The one you have was chosen by somebody else."
    :foot="session.me ? `Signed in as ${session.me.username}` : ''"
  >
    <form class="nb-form" novalidate @submit.prevent="submit">
      <BaseNote v-if="error && !Object.keys(fields).length" tone="danger" role="alert">{{ error }}</BaseNote>
      <input type="text" autocomplete="username" :value="session.me?.username" hidden readonly />
      <BaseField
        ref="first"
        v-model="given"
        label="The password you were given"
        type="password"
        autocomplete="current-password"
        :wrong="fields.current"
      />
      <NewPassword
        ref="twice"
        v-model="password"
        label="New password"
        help="At least 12 characters."
        :wrong="fields.password"
      />
      <div class="d-grid gap-2">
        <button type="submit" class="btn btn-primary" :disabled="busy || twice?.wrong">Save and go on</button>
        <button type="button" class="btn btn-soft" :disabled="leaving" @click="signOut">Sign out</button>
      </div>
    </form>
  </AppDoor>
</template>

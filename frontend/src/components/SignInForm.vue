<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useTemplateRef } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseTick from "@/components/BaseTick.vue";
import type { Way } from "@/stores/session";

// What people sign in with: a name and a password, or a button for each provider that looks after accounts. Whoever sets
// those up is shown it too, and can only look at it then (shown). A browser must not take that for a place to fill in what
// it knows of them.
const props = defineProps<{
  ways: Way[];
  says?: string; // why it did not work
  wrong?: boolean; // because of the password
  busy?: boolean;
  next?: string; // the page that they want to go to
  apart?: boolean; // the buttons open another tab
  shown?: boolean;
}>();
const username = defineModel<string>("username", { default: "" });
const password = defineModel<string>("password", { default: "" });
const remember = defineModel<boolean>("remember", { default: false });
const emit = defineEmits<{ signIn: [] }>();

const name = useTemplateRef("name");
const secret = useTemplateRef("secret");
defineExpose({ toName: () => name.value?.focus(), toPassword: () => secret.value?.focus() });

// leadsTo is where the server sends somebody to the provider from. It has them back at the page that they wanted.
function leadsTo(way: Way): string | undefined {
  if (props.shown) return undefined;
  const wants = new URLSearchParams();
  if (props.next && props.next !== "/") wants.set("next", props.next);
  if (remember.value) wants.set("remember", "true");
  return `/api/v1/sso/${way.kind}/sign-in${wants.size ? `?${wants}` : ""}`;
}
</script>

<template>
  <form class="nb-form" novalidate @submit.prevent="emit('signIn')">
    <BaseNote v-if="says" :tone="wrong ? 'danger' : 'warning'" role="alert">{{ says }}</BaseNote>
    <BaseField
      ref="name"
      v-model="username"
      label="Username"
      :autocomplete="shown ? 'off' : 'username'"
      :readonly="shown"
    />
    <BaseField
      ref="secret"
      v-model="password"
      label="Password"
      :type="shown ? 'text' : 'password'"
      :autocomplete="shown ? 'off' : 'current-password'"
      :readonly="shown"
    />
    <BaseTick v-model="remember" label="Stay signed in" />
    <button type="submit" class="btn btn-primary" :disabled="busy">Sign in</button>
  </form>
  <template v-if="ways.length">
    <p class="nb-or">or</p>
    <div class="d-grid gap-2">
      <a
        v-for="way in ways"
        :key="way.kind"
        class="btn btn-soft"
        :href="leadsTo(way)"
        :target="apart ? '_blank' : undefined"
        >{{ way.name }}</a
      >
    </div>
    <p v-if="apart" class="form-text">That opens in another tab. Come back to this one when you are signed in.</p>
  </template>
</template>

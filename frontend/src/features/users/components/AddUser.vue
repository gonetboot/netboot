<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import CardChoice from "@/components/CardChoice.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import { useAction } from "@/composables/useAction";
import { RANKS, ROLES, type Role } from "@/content/roles";
import { addUser } from "@/features/users/api";
import GivenPassword from "@/features/users/components/GivenPassword.vue";
import { useToastsStore } from "@/stores/toasts";

const emit = defineEmits<{ close: []; added: [] }>();

const toasts = useToastsStore();

const username = ref("");
const role = ref<Role>("operator");
const password = ref("");
const cards = RANKS.map((value) => ({ value, name: ROLES[value].name, says: ROLES[value].can }));

const { run, busy, error, fields } = useAction(async () => {
  const user = await addUser({ username: username.value, password: password.value, role: role.value });
  toasts.done(`${user.username} is added.`, "They choose their own password when they first sign in.");
  emit("added");
  emit("close");
});
</script>

<template>
  <MakeWindow
    title="Add a user"
    :name="username || 'Somebody new'"
    :says="`${ROLES[role].can}.`"
    act="Add user"
    :busy="busy"
    :error="Object.keys(fields).length ? '' : error"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><PersonPicture :role="role" size="xl" /></template>
    <BaseField v-model="username" label="Username" autofocus :wrong="fields.username" />
    <CardChoice v-model="role" label="What they can do" :cards="cards" :wrong="fields.role" />
    <GivenPassword
      v-model="password"
      label="First password"
      help="At least 12 characters. They choose their own when they first sign in."
      :wrong="fields.password"
    />
  </MakeWindow>
</template>

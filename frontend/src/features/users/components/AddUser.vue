<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import CardChoice from "@/components/CardChoice.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import SelectField from "@/components/SelectField.vue";
import { useAction } from "@/composables/useAction";
import { RANKS, ROLES, type Role } from "@/content/roles";
import { addUser } from "@/features/users/api";
import GivenPassword from "@/features/users/components/GivenPassword.vue";
import { useToastsStore } from "@/stores/toasts";

// Where there is a directory, somebody can be had from it before they first come.
const props = defineProps<{ directory?: boolean }>();
const emit = defineEmits<{ close: []; added: [] }>();

const toasts = useToastsStore();

const username = ref("");
const source = ref<"local" | "directory">("local");
const isHere = computed(() => !props.directory || source.value === "local");
const PLACES = [
  { value: "local" as const, name: "Here" },
  { value: "directory" as const, name: "In the directory" },
];

const role = ref<Role>("operator");
const password = ref("");
const cards = RANKS.map((value) => ({ value, name: ROLES[value].name, says: ROLES[value].can }));

const { run, busy, error, fields } = useAction(async () => {
  const user = await addUser(
    isHere.value
      ? { username: username.value, password: password.value, role: role.value }
      : { username: username.value, source: "directory" },
  );
  toasts.done(
    `${user.username} is added.`,
    isHere.value
      ? "They choose their own password when they first sign in."
      : "They sign in with the password they have in the directory.",
  );
  emit("added");
  emit("close");
});
</script>

<template>
  <MakeWindow
    title="Add a user"
    :name="username || 'Somebody new'"
    :says="isHere ? `${ROLES[role].can}.` : 'Their groups say what they can do.'"
    act="Add user"
    :busy="busy"
    :error="Object.keys(fields).length ? '' : error"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><PersonPicture :role="isHere ? role : ''" size="xl" /></template>
    <div class="nb-form" :class="{ 'nb-form-two': directory }">
      <BaseField v-model="username" label="Username" autofocus :wrong="fields.username" />
      <SelectField
        v-if="directory"
        v-model="source"
        label="Password kept"
        :options="PLACES"
        :help="isHere ? '' : 'Their name, email and groups are looked up there.'"
        :wrong="fields.source"
      />
    </div>
    <template v-if="isHere">
      <CardChoice v-model="role" label="What they can do" :cards="cards" :wrong="fields.role" />
      <GivenPassword
        v-model="password"
        label="First password"
        help="At least 12 characters. They choose their own when they first sign in."
        :wrong="fields.password"
      />
    </template>
  </MakeWindow>
</template>

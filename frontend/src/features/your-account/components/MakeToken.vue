<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import CardChoice from "@/components/CardChoice.vue";
import CodeLines from "@/components/CodeLines.vue";
import CopyField from "@/components/CopyField.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import SelectField from "@/components/SelectField.vue";
import { useAction } from "@/composables/useAction";
import { RANKS, ROLES, type Role } from "@/content/roles";
import { makeToken } from "@/features/your-account/api";
import { useSessionStore } from "@/stores/session";
import { date } from "@/utils/time";

const emit = defineEmits<{ close: []; made: [] }>();

const session = useSessionStore();
const today = new Date();
const inDays = (days: number): Date =>
  new Date(today.getFullYear(), today.getMonth(), today.getDate() + days, 23, 59, 59);

const name = ref("");
const role = ref<Role>("viewer");
const until = ref("365"); // days, or one of the two that are none
const day = ref("");

// A token may do no more than whoever makes it, and none decides who can sign in: with that it could make itself another.
const roles = computed(() =>
  RANKS.filter((one) => session.can(one)).map((one) => ({
    value: one,
    name: ROLES[one].name,
    says: one === "admin" ? "Everything, with the settings, but not who can sign in" : ROLES[one].can,
  })),
);
const says = computed(() => `${roles.value.find((one) => one.value === role.value)?.says}.`);

const untils = [
  { value: "30", name: `For 30 days, to ${date(inDays(30))}` },
  { value: "90", name: `For 90 days, to ${date(inDays(90))}` },
  { value: "365", name: `For a year, to ${date(inDays(365))}` },
  { value: "day", name: "To a day I choose" },
  { value: "never", name: "Until it is revoked" },
];

const earliest = [today.getFullYear(), today.getMonth() + 1, today.getDate()]
  .map((part) => String(part).padStart(2, "0"))
  .join("-");

// expires is the end of the last day, as it is where whoever makes it is.
function expires(): string | null {
  if (until.value === "never") return null;
  if (until.value !== "day") return inDays(Number(until.value)).toISOString();
  const [year, month, date] = day.value.split("-").map(Number);
  return new Date(year!, month! - 1, date, 23, 59, 59).toISOString();
}

const token = ref("");
const { run, busy, error, fields } = useAction(async () => {
  const made = await makeToken({ name: name.value, role: role.value, expires_at: expires() });
  token.value = made.token;
  name.value = made.name;
  emit("made");
});

const example = computed(() => `curl -H "Authorization: Bearer ${token.value}" ${location.origin}/api/v1/auth/me`);
</script>

<template>
  <MakeWindow
    v-if="!token"
    title="Make a token"
    :name="name || 'A new token'"
    :says="says"
    act="Make it"
    :off="until === 'day' && !day"
    :busy="busy"
    :error="Object.keys(fields).length ? '' : error"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><BasePicture icon="key" colour="gold" size="xl" /></template>
    <BaseField v-model="name" label="What will use it" autocapitalize="sentences" autofocus :wrong="fields.name" />
    <CardChoice v-model="role" label="What it can do" :cards="roles" :wrong="fields.role" />
    <SelectField
      v-model="until"
      label="Until when"
      :options="untils"
      :wrong="until === 'day' ? '' : fields.expires_at"
    />
    <BaseField
      v-if="until === 'day'"
      v-model="day"
      label="Its last day"
      type="date"
      :min="earliest"
      :wrong="fields.expires_at"
    />
  </MakeWindow>
  <BaseWindow
    v-else
    :title="`${name} has its token`"
    lead="Copy it now. It is not shown again, here or anywhere."
    stay
    @close="emit('close')"
  >
    <div class="nb-form">
      <CopyField label="The token" :value="token" />
      <div>
        <p class="form-label">Try it</p>
        <CodeLines :text="example" wrap label="A command that uses the token" />
      </div>
    </div>
    <template #foot>
      <button type="button" class="btn btn-primary" @click="emit('close')">I have copied it</button>
    </template>
  </BaseWindow>
</template>

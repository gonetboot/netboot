<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import AskWindow from "@/components/AskWindow.vue";
import BaseChip from "@/components/BaseChip.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { endOtherSessions, endSession, getSessions, type Session } from "@/features/your-account/api";
import ChangePassword from "@/features/your-account/components/ChangePassword.vue";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";
import { browserOf } from "@/utils/browser";
import { ago } from "@/utils/time";

const session = useSessionStore();
const toasts = useToastsStore();
const now = useNow();

const sessions = useLoad(getSessions);
onMounted(sessions.load);
const others = computed(() => (sessions.data.value ?? []).filter((one) => !one.current).length);

const {
  run: endOthers,
  busy: ending,
  error: notEnded,
} = useAction(async () => {
  await endOtherSessions();
  await sessions.load();
  toasts.done("Every other place is signed out.");
});
async function everywhereElse(): Promise<void> {
  if (!(await endOthers()) && notEnded.value) toasts.failed("Signing them out did not work.", notEnded.value);
}

const asked = ref<Session | null>(null);
const { run, busy, error, clear } = useAction(async (one: Session) => {
  await endSession(one.id);
  await sessions.load();
  asked.value = null;
  toasts.done(`${browserOf(one.browser).name} is signed out.`);
});
function ask(one: Session): void {
  clear();
  asked.value = one;
}

const changing = ref(false);
</script>

<template>
  <PageHeader title="Sessions" lead="The browsers you are signed in with.">
    <button v-if="others" type="button" class="btn btn-tile" :disabled="ending" @click="everywhereElse">
      Sign out everywhere else
    </button>
  </PageHeader>
  <BaseLoaded v-slot="{ data }" :of="sessions" what="the sessions">
    <BaseTile>
      <ul class="nb-rows">
        <BaseRow v-for="one in data" :key="one.id" :name="browserOf(one.browser).name" :title="one.browser" under>
          <template #picture>
            <BasePicture :icon="browserOf(one.browser).icon" :colour="one.current ? 'teal' : undefined" />
          </template>
          <template #chip><BaseChip v-if="one.current" tone="success">This one</BaseChip></template>
          From {{ one.address }}, {{ one.current ? "in use now" : `last used ${ago(new Date(one.last_seen_at), now)}` }}
          <template v-if="!one.current" #end>
            <button type="button" class="btn btn-sm btn-soft" @click="ask(one)">
              Sign out…<span class="visually-hidden">{{ browserOf(one.browser).name }}</span>
            </button>
          </template>
        </BaseRow>
      </ul>
    </BaseTile>
    <BaseNote v-if="others && session.me?.source === 'local'" icon="info-circle">
      One you do not know? Sign it out, and
      <button type="button" class="nb-link" @click="changing = true">change your password</button>.
    </BaseNote>
  </BaseLoaded>
  <AskWindow
    v-if="asked"
    :title="`Sign ${browserOf(asked.browser).name} out?`"
    act="Sign it out"
    danger
    :busy="busy"
    :error="error"
    :will="[
      {
        icon: 'box-arrow-right',
        what: 'That browser has to sign in again',
        more: 'Whoever uses it is asked for your password.',
      },
      {
        icon: 'key',
        what: 'Do you not know it?',
        more: 'Then change your password too: whoever it is had it.',
      },
    ]"
    @act="run(asked)"
    @close="asked = null"
  >
    <template #picture><BasePicture :icon="browserOf(asked.browser).icon" size="lg" /></template>
    It was last used {{ ago(new Date(asked.last_seen_at), now, true) }}, from {{ asked.address }}.
  </AskWindow>
  <ChangePassword v-if="changing" @close="changing = false" @changed="sessions.load" />
</template>

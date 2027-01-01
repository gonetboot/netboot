<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import PageHeader from "@/components/PageHeader.vue";
import PageHero from "@/components/PageHero.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import RoleChip from "@/components/RoleChip.vue";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { DEEDS, ROLES } from "@/content/roles";
import { SOURCES } from "@/content/sources";
import { endOf, getSessions, getTokens, type Session } from "@/features/your-account/api";
import ChangePassword from "@/features/your-account/components/ChangePassword.vue";
import { useSessionStore } from "@/stores/session";
import { browserOf } from "@/utils/browser";
import { date } from "@/utils/time";
import { capital, count, listed } from "@/utils/words";

const session = useSessionStore();
const me = computed(() => session.me!); // the router lets nobody else come here
const about = computed(() => {
  const names = [me.value.full_name && me.value.username, me.value.email].filter(Boolean).join(", ");
  return `${names && `${names}. `}Here since ${date(new Date(me.value.created_at))}.`;
});

const now = useNow();
const { data: sessions, load: loadSessions } = useLoad(getSessions);
const { data: tokens, load: loadTokens } = useLoad(getTokens);
const working = computed(() => tokens.value?.filter((token) => !endOf(token, now.value)));

function loadAll(): void {
  void loadSessions();
  void loadTokens();
}
onMounted(loadAll);

// Until they are read, and where they cannot be, the two are only links to the pages that say more.
const placesName = computed(() => {
  const n = sessions.value?.length;
  return n ? `${count(n, "place")} ${n === 1 ? "is" : "are"} signed in` : "Sessions";
});
const tokensName = computed(() => {
  const n = working.value?.length;
  if (n === undefined) return "API tokens";
  return n ? `${count(n, "token")} ${n === 1 ? "acts" : "act"} for you` : "No token acts for you";
});

// places are the others that somebody is signed in at, by what they are: "a phone and 2 computers".
function places(all: Session[]): string {
  const kinds = all.filter((one) => !one.current).map((one) => browserOf(one.browser).kind);
  const others = [...new Set(kinds)].map((kind) => {
    const n = kinds.filter((one) => one === kind).length;
    return n === 1 ? `a ${kind}` : count(n, kind);
  });
  return listed(["This browser", ...others]);
}

const changing = ref(false);
</script>

<template>
  <PageHeader title="Profile" lead="You, as everybody here sees you." />
  <PageHero level="h2" :title="me.full_name || me.username">
    <template #picture><PersonPicture :role="me.role" size="xl" /></template>
    <template #chip><RoleChip :role="me.role" /></template>
    {{ about }}
  </PageHero>
  <div class="grid">
    <BaseTile title="How you sign in" class="g-col-12 g-col-lg-7 align-self-start">
      <ul class="nb-rows nb-rows-tight">
        <BaseRow v-if="me.source === 'local'" :name="capital(SOURCES.local)" under>
          <template #picture><BasePicture icon="key" size="sm" /></template>
          Changing it signs you out everywhere else
          <template #end>
            <button type="button" class="btn btn-sm btn-soft" @click="changing = true">Change password…</button>
          </template>
        </BaseRow>
        <BaseRow v-else name="With your organisation">
          <template #picture><BasePicture icon="box-arrow-in-right" size="sm" /></template>
          It looks after your password, so it is not changed here
        </BaseRow>
        <BaseRow :name="placesName" :to="{ name: 'settings-sessions' }">
          <template #picture><BasePicture icon="laptop" size="sm" /></template>
          {{ sessions ? places(sessions) : "The browsers you are signed in with" }}
        </BaseRow>
        <BaseRow :name="tokensName" :to="{ name: 'settings-tokens' }">
          <template #picture><BasePicture icon="braces" size="sm" /></template>
          {{ listed((working ?? []).map((token) => token.name)) || "One lets a script use Netboot as you" }}
        </BaseRow>
      </ul>
    </BaseTile>
    <BaseTile :title="`What ${ROLES[me.role].one} can do`" class="g-col-12 g-col-lg-5 align-self-start">
      <ul class="nb-steps">
        <li v-for="deed in DEEDS" :key="deed.words" :class="{ 'nb-step-todo': !session.can(deed.role) }">
          <span class="nb-disc" :class="session.can(deed.role) ? 'nb-disc-ok' : 'nb-disc-todo'" aria-hidden="true">
            <i class="bi" :class="session.can(deed.role) ? 'bi-check-lg' : 'bi-x-lg'"></i>
          </span>
          <span>
            {{ deed.words }}
            <span v-if="!session.can(deed.role)" class="visually-hidden">(takes {{ ROLES[deed.role].one }})</span>
          </span>
        </li>
      </ul>
    </BaseTile>
  </div>
  <ChangePassword v-if="changing" @close="changing = false" @changed="loadAll" />
</template>

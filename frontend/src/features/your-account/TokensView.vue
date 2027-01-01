<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import AskWindow from "@/components/AskWindow.vue";
import BaseChip from "@/components/BaseChip.vue";
import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import PageHeader from "@/components/PageHeader.vue";
import RoleChip from "@/components/RoleChip.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { endOf, getTokens, revokeToken, type Token } from "@/features/your-account/api";
import MakeToken from "@/features/your-account/components/MakeToken.vue";
import { useToastsStore } from "@/stores/toasts";
import { ago, shortDate } from "@/utils/time";

const toasts = useToastsStore();
const now = useNow();

const tokens = useLoad(getTokens);
onMounted(tokens.load);

// Those that work first, and each of the two with the newest first, as they come.
const sorted = computed(() =>
  (tokens.data.value ?? [])
    .map((token) => ({ token, ended: endOf(token, now.value) }))
    .sort((a, b) => Number(!!a.ended) - Number(!!b.ended)),
);

function until(token: Token): string {
  return token.expires_at ? `until ${shortDate(new Date(token.expires_at), now.value)}` : "until it is revoked";
}
const lastUsed = (token: Token): string =>
  token.last_used_at ? `last used ${ago(new Date(token.last_used_at), now.value)}` : "never used";

const making = ref(false);

const asked = ref<Token | null>(null);
const { run, busy, error, clear } = useAction(async (token: Token) => {
  await revokeToken(token.id);
  await tokens.load();
  asked.value = null;
  toasts.done(`${token.name} is revoked.`);
});
function ask(token: Token): void {
  clear();
  asked.value = token;
}
</script>

<template>
  <PageHeader title="API tokens" lead="For scripts. A token cannot sign in, change a password or make another token.">
    <RouterLink class="btn btn-soft" :to="{ name: 'settings-api' }">API docs</RouterLink>
    <button type="button" class="btn btn-primary" @click="making = true">Make a token</button>
  </PageHeader>
  <BaseLoaded :of="tokens" what="the tokens">
    <BaseEmptyState v-if="!sorted.length" icon="key" title="No tokens yet">
      A token lets a script use the API as you, with your role or a smaller one.
      <template #acts>
        <button type="button" class="btn btn-primary" @click="making = true">Make a token</button>
      </template>
    </BaseEmptyState>
    <BaseTile v-else>
      <ul class="nb-rows">
        <BaseRow v-for="{ token, ended } in sorted" :key="token.id" :name="token.name" under>
          <template #picture><BasePicture icon="key" :colour="ended ? undefined : 'gold'" /></template>
          <template #chip>
            <BaseChip v-if="ended">{{ token.revoked_at ? "Revoked" : "Ended" }} {{ shortDate(ended, now) }}</BaseChip>
            <RoleChip v-else :role="token.role" />
          </template>
          <code>{{ token.prefix }}…</code>, {{ lastUsed(token) }}{{ ended ? "" : `, ${until(token)}` }}
          <template v-if="!ended" #end>
            <button type="button" class="btn btn-sm btn-soft" @click="ask(token)">
              Revoke…<span class="visually-hidden">{{ token.name }}</span>
            </button>
          </template>
        </BaseRow>
      </ul>
    </BaseTile>
  </BaseLoaded>
  <MakeToken v-if="making" @close="making = false" @made="tokens.load" />
  <AskWindow
    v-if="asked"
    :title="`Revoke ${asked.name}?`"
    act="Revoke"
    danger
    :busy="busy"
    :error="error"
    :will="[
      {
        icon: 'x-lg',
        what: 'What uses it stops working at once',
        more: 'It is told that the token is not valid.',
        bad: true,
      },
      {
        icon: 'arrow-repeat',
        what: 'It can’t be brought back',
        more: 'Make a new one and put it where the old one was.',
      },
    ]"
    @act="run(asked)"
    @close="asked = null"
  >
    <template #picture><BasePicture icon="key" colour="gold" size="lg" /></template>
    <template v-if="asked.last_used_at">
      It was last used {{ ago(new Date(asked.last_used_at), now, true) }}, so something may still be using it.
    </template>
    <template v-else>Nothing has used it so far.</template>
  </AskWindow>
</template>

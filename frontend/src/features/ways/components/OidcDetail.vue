<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useTemplateRef } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseTile from "@/components/BaseTile.vue";
import CopyField from "@/components/CopyField.vue";
import type { OidcWay } from "@/features/ways/api";
import ButtonSeen from "@/features/ways/components/ButtonSeen.vue";
import GroupRoles from "@/features/ways/components/GroupRoles.vue";
import SecretField from "@/features/ways/components/SecretField.vue";
import TryProvider from "@/features/ways/components/TryProvider.vue";
import WayPage from "@/features/ways/components/WayPage.vue";
import { useWay } from "@/features/ways/composables/useWay";
import { plain, PLAIN } from "@/features/ways/words";

const props = defineProps<{ way: OidcWay }>();
const emit = defineEmits<{ changed: [] }>();

const page = useTemplateRef<{ toWrong: () => boolean }>("page");
const { form, on, trial } = useWay({
  way: () => props.way,
  changed: () => emit("changed"),
  toWrong: () => page.value?.toWrong() ?? false,
});
const { draft, fields } = form;

const usual = computed(() => `${props.way.address}/api/v1/sso/oidc/callback`);
const back = computed(() => draft.value.oidc_redirect_url.trim() || usual.value);
</script>

<template>
  <WayPage
    ref="page"
    v-model:on="on"
    :way="way"
    :form="form"
    :seldom="['oidc_scopes', 'oidc_username_claim', 'oidc_groups_claim', 'oidc_redirect_url']"
    :usual="{ oidc_redirect_url: usual }"
  >
    <BaseTile title="Give your provider this">
      <div class="nb-form">
        <CopyField
          label="Redirect URI"
          :value="back"
          help="Register Netboot there as a web application. The address has to match exactly."
        />
        <BaseNote v-if="plain(back)" icon="info-circle">
          Many providers send people back only to an address that begins with https://.
        </BaseNote>
      </div>
    </BaseTile>
    <BaseTile title="What it gives you">
      <div class="nb-form grid">
        <BaseField
          v-model="draft.oidc_issuer"
          class="g-col-12"
          label="Issuer"
          mono
          placeholder="https://login.example.com"
          help="The address its .well-known/openid-configuration is under."
          :fixed="way.fixed.oidc_issuer"
          :wrong="fields.oidc_issuer"
        />
        <BaseNote v-if="plain(draft.oidc_issuer)" class="g-col-12" tone="warning">
          Without https, somebody on the network could pose as your provider, and sign in as anybody.
        </BaseNote>
        <BaseField
          v-model="draft.oidc_client_id"
          class="g-col-12 g-col-sm-6"
          label="Client ID"
          mono
          :fixed="way.fixed.oidc_client_id"
          :wrong="fields.oidc_client_id"
        />
        <SecretField
          v-model="draft.oidc_client_secret"
          class="g-col-12 g-col-sm-6"
          label="Client secret"
          :saved="way.secrets.oidc_client_secret"
          help="Empty for a public client."
          :fixed="way.fixed.oidc_client_secret"
          :wrong="fields.oidc_client_secret"
        />
        <BaseField
          v-model="draft.oidc_name"
          class="g-col-12"
          label="What the button says"
          :placeholder="PLAIN.oidc"
          autocapitalize="sentences"
          :fixed="way.fixed.oidc_name"
          :wrong="fields.oidc_name"
        />
      </div>
    </BaseTile>
    <GroupRoles
      v-model:groups="draft.oidc_group_roles"
      v-model:others="draft.oidc_default_role"
      group="Group"
      placeholder="netboot-admins"
      by="By the groups your provider sends."
      :fresh="!way.set_up"
      :fixed="{ groups: way.fixed.oidc_group_roles, others: way.fixed.oidc_default_role }"
      :wrong="{ groups: fields.oidc_group_roles, others: fields.oidc_default_role }"
    />

    <template #side>
      <ButtonSeen :says="draft.oidc_name.trim() || PLAIN.oidc" />
      <TryProvider :trial="trial" />
    </template>

    <template #seldom>
      <BaseField
        v-model="draft.oidc_scopes"
        class="g-col-12"
        label="Scopes"
        mono
        placeholder="openid profile email"
        help="Add the one that makes your provider send groups, if it needs one."
        :fixed="way.fixed.oidc_scopes"
        :wrong="fields.oidc_scopes"
      />
      <BaseField
        v-model="draft.oidc_username_claim"
        class="g-col-12 g-col-sm-6"
        label="Username"
        mono
        placeholder="preferred_username"
        :fixed="way.fixed.oidc_username_claim"
        :wrong="fields.oidc_username_claim"
      />
      <BaseField
        v-model="draft.oidc_groups_claim"
        class="g-col-12 g-col-sm-6"
        label="Groups"
        mono
        placeholder="groups"
        :fixed="way.fixed.oidc_groups_claim"
        :wrong="fields.oidc_groups_claim"
      />
      <BaseField
        v-model="draft.oidc_redirect_url"
        class="g-col-12"
        label="Redirect URI"
        mono
        :placeholder="usual"
        help="Change it only if people reach this server at another address than you do."
        :fixed="way.fixed.oidc_redirect_url"
        :wrong="fields.oidc_redirect_url"
      />
    </template>
  </WayPage>
</template>

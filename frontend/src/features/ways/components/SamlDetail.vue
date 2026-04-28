<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseTile from "@/components/BaseTile.vue";
import CopyField from "@/components/CopyField.vue";
import { metadataOf, type SamlWay } from "@/features/ways/api";
import ButtonSeen from "@/features/ways/components/ButtonSeen.vue";
import GroupRoles from "@/features/ways/components/GroupRoles.vue";
import MakeKey from "@/features/ways/components/MakeKey.vue";
import ProviderMetadata from "@/features/ways/components/ProviderMetadata.vue";
import ServerCertificate from "@/features/ways/components/ServerCertificate.vue";
import TryProvider from "@/features/ways/components/TryProvider.vue";
import WayPage from "@/features/ways/components/WayPage.vue";
import { useWay } from "@/features/ways/composables/useWay";
import { plain, PLAIN } from "@/features/ways/words";

const props = defineProps<{ way: SamlWay }>();
const emit = defineEmits<{ changed: [] }>();

const page = useTemplateRef<{ toWrong: () => boolean }>("page");
const { form, on, trial } = useWay({
  way: () => props.way,
  changed: () => emit("changed"),
  toWrong: () => page.value?.toWrong() ?? false,
});
const { draft, fields } = form;

// What the provider is told follows from the address that people reach this server at.
const root = computed(() => draft.value.saml_root_url.trim().replace(/\/+$/, "") || props.way.address);
const isOne = computed(() => URL.canParse(root.value));
const usual = computed(() => `${root.value}/api/v1/sso/saml/metadata`);
const entity = computed(() => draft.value.saml_entity_id.trim() || usual.value);

const asks = ref(false);
</script>

<template>
  <WayPage
    ref="page"
    v-model:on="on"
    :way="way"
    :form="form"
    :seldom="['saml_attr_username', 'saml_attr_email', 'saml_attr_full_name', 'saml_attr_groups', 'saml_entity_id']"
  >
    <BaseTile title="Give your identity provider this">
      <div class="nb-form">
        <BaseField
          v-model="draft.saml_root_url"
          label="This server’s address"
          mono
          :placeholder="way.address"
          help="As people reach it. The other two are worked out from it."
          :fixed="way.fixed.saml_root_url"
          :wrong="fields.saml_root_url"
        />
        <BaseNote v-if="plain(root)" icon="info-circle">
          Many providers send people back only to an address that begins with https://.
        </BaseNote>
        <CopyField label="Single sign-on URL" :value="`${root}/api/v1/sso/saml/callback`" />
        <CopyField label="Entity ID" :value="entity" />
        <div v-if="way.certificate && isOne">
          <a class="btn btn-sm btn-soft" :href="metadataOf(root, draft.saml_entity_id.trim())" download>
            <i class="bi bi-download" aria-hidden="true"></i>Download it as a file
          </a>
        </div>
      </div>
    </BaseTile>
    <BaseTile title="What it gives you">
      <div class="nb-form">
        <ProviderMetadata
          v-model:url="draft.saml_metadata_url"
          v-model:xml="draft.saml_metadata_xml"
          :fixed="{ url: way.fixed.saml_metadata_url, xml: way.fixed.saml_metadata_xml }"
          :wrong="{ url: fields.saml_metadata_url, xml: fields.saml_metadata_xml }"
        />
        <BaseField
          v-model="draft.saml_name"
          label="What the button says"
          :placeholder="PLAIN.saml"
          autocapitalize="sentences"
          :fixed="way.fixed.saml_name"
          :wrong="fields.saml_name"
        />
      </div>
    </BaseTile>
    <GroupRoles
      v-model:groups="draft.saml_group_roles"
      v-model:others="draft.saml_default_role"
      group="Group"
      placeholder="netboot-admins"
      by="By what the assertion’s groups attribute says."
      :fresh="!way.set_up"
      :fixed="{ groups: way.fixed.saml_group_roles, others: way.fixed.saml_default_role }"
      :wrong="{ groups: fields.saml_group_roles, others: fields.saml_default_role }"
    />

    <template #side>
      <ButtonSeen :says="draft.saml_name.trim() || PLAIN.saml" />
      <TryProvider :trial="trial" />
      <ServerCertificate v-if="way.certificate" :certificate="way.certificate" @make="asks = true" />
    </template>

    <template #seldom>
      <BaseField
        v-model="draft.saml_attr_username"
        class="g-col-12 g-col-sm-6"
        label="Username"
        mono
        placeholder="uid"
        :fixed="way.fixed.saml_attr_username"
        :wrong="fields.saml_attr_username"
      />
      <BaseField
        v-model="draft.saml_attr_email"
        class="g-col-12 g-col-sm-6"
        label="Email"
        mono
        placeholder="mail"
        :fixed="way.fixed.saml_attr_email"
        :wrong="fields.saml_attr_email"
      />
      <BaseField
        v-model="draft.saml_attr_full_name"
        class="g-col-12 g-col-sm-6"
        label="Full name"
        mono
        placeholder="displayName"
        :fixed="way.fixed.saml_attr_full_name"
        :wrong="fields.saml_attr_full_name"
      />
      <BaseField
        v-model="draft.saml_attr_groups"
        class="g-col-12 g-col-sm-6"
        label="Groups"
        mono
        placeholder="groups"
        :fixed="way.fixed.saml_attr_groups"
        :wrong="fields.saml_attr_groups"
      />
      <BaseField
        v-model="draft.saml_entity_id"
        class="g-col-12"
        label="Entity ID"
        mono
        :placeholder="usual"
        help="What this server calls itself to the identity provider, if something else has to be."
        :fixed="way.fixed.saml_entity_id"
        :wrong="fields.saml_entity_id"
      />
    </template>
  </WayPage>
  <MakeKey
    v-if="asks && way.certificate"
    :way="way"
    :address="root"
    :replaces="way.certificate.sha256"
    @close="asks = false"
    @made="emit('changed')"
  />
</template>

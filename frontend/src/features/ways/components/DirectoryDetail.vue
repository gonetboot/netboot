<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useTemplateRef } from "vue";

import AreaField from "@/components/AreaField.vue";
import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseTick from "@/components/BaseTick.vue";
import BaseTile from "@/components/BaseTile.vue";
import type { DirectoryWay } from "@/features/ways/api";
import GroupRoles from "@/features/ways/components/GroupRoles.vue";
import SecretField from "@/features/ways/components/SecretField.vue";
import TryDirectory from "@/features/ways/components/TryDirectory.vue";
import WayPage from "@/features/ways/components/WayPage.vue";
import { useWay } from "@/features/ways/composables/useWay";
import { plain } from "@/features/ways/words";

const props = defineProps<{ way: DirectoryWay }>();
const emit = defineEmits<{ changed: [] }>();

const page = useTemplateRef<{ toWrong: () => boolean }>("page");
const { form, on, trial } = useWay({
  way: () => props.way,
  changed: () => emit("changed"),
  toWrong: () => page.value?.toWrong() ?? false,
});
const { draft, fields } = form;

function ticked(name: "directory_start_tls" | "directory_insecure_skip_verify") {
  return computed({
    get: () => draft.value[name] === "true",
    set: (is) => (draft.value[name] = is ? "true" : "false"),
  });
}
const startTLS = ticked("directory_start_tls");
const unchecked = ticked("directory_insecure_skip_verify");

const open = computed(() => plain(draft.value.directory_url) && !startTLS.value);
function encrypt(): void {
  // Port 389 is the one that is not encrypted, and 636 the one that is meant when nothing is said.
  draft.value.directory_url = draft.value.directory_url
    .trim()
    .replace(/^ldap:/i, "ldaps:")
    .replace(/:389$/, "");
}
</script>

<template>
  <WayPage
    ref="page"
    v-model:on="on"
    :way="way"
    :form="form"
    :seldom="[
      'directory_user_filter',
      'directory_attr_username',
      'directory_attr_email',
      'directory_attr_full_name',
      'directory_timeout',
      'directory_ca_certificate',
      'directory_start_tls',
      'directory_insecure_skip_verify',
    ]"
  >
    <BaseTile title="Where it is">
      <div class="nb-form">
        <BaseField
          v-model="draft.directory_url"
          label="Address"
          mono
          placeholder="ldaps://dc.example.com"
          :fixed="way.fixed.directory_url"
          :wrong="fields.directory_url"
        />
        <BaseNote v-if="open" tone="warning">
          Passwords would cross the network unencrypted.
          <template v-if="!way.fixed.directory_url" #end>
            <button type="button" class="btn btn-sm btn-tile" @click="encrypt">Encrypt it</button>
          </template>
        </BaseNote>
        <BaseField
          v-model="draft.directory_base_dn"
          label="Where to look for people"
          mono
          placeholder="dc=example,dc=com"
          :fixed="way.fixed.directory_base_dn"
          :wrong="fields.directory_base_dn"
        />
      </div>
    </BaseTile>
    <BaseTile title="The account it looks people up with">
      <div class="nb-form">
        <BaseField
          v-model="draft.directory_bind_dn"
          label="Bind account"
          mono
          placeholder="cn=netboot,ou=service,dc=example,dc=com"
          help="Empty for a directory that lets anybody look. Active Directory does not."
          :fixed="way.fixed.directory_bind_dn"
          :wrong="fields.directory_bind_dn"
        />
        <SecretField
          v-model="draft.directory_bind_password"
          label="Its password"
          :saved="way.secrets.directory_bind_password"
          help="Kept encrypted, and never shown again. A new address needs it typed again."
          :fixed="way.fixed.directory_bind_password"
          :wrong="fields.directory_bind_password"
        />
      </div>
    </BaseTile>
    <GroupRoles
      v-model:groups="draft.directory_group_roles"
      v-model:others="draft.directory_default_role"
      group="The group’s distinguished name"
      placeholder="cn=netboot-admins,ou=groups,dc=example,dc=com"
      long
      by="By the groups in a person’s memberOf."
      :fresh="!way.set_up"
      :fixed="{ groups: way.fixed.directory_group_roles, others: way.fixed.directory_default_role }"
      :wrong="{ groups: fields.directory_group_roles, others: fields.directory_default_role }"
    />

    <template #side><TryDirectory :trial="trial" /></template>

    <template #seldom>
      <BaseField
        v-model="draft.directory_user_filter"
        class="g-col-12"
        label="How to find a person"
        mono
        placeholder="(&(objectClass=person)(|(sAMAccountName=%s)(userPrincipalName=%s)(uid=%s)))"
        help="%s is what they typed."
        :fixed="way.fixed.directory_user_filter"
        :wrong="fields.directory_user_filter"
      />
      <BaseField
        v-model="draft.directory_attr_username"
        class="g-col-12 g-col-sm-4"
        label="Username"
        mono
        placeholder="sAMAccountName"
        :fixed="way.fixed.directory_attr_username"
        :wrong="fields.directory_attr_username"
      />
      <BaseField
        v-model="draft.directory_attr_email"
        class="g-col-12 g-col-sm-4"
        label="Email"
        mono
        placeholder="mail"
        :fixed="way.fixed.directory_attr_email"
        :wrong="fields.directory_attr_email"
      />
      <BaseField
        v-model="draft.directory_attr_full_name"
        class="g-col-12 g-col-sm-4"
        label="Full name"
        mono
        placeholder="displayName"
        :fixed="way.fixed.directory_attr_full_name"
        :wrong="fields.directory_attr_full_name"
      />
      <BaseField
        v-model="draft.directory_timeout"
        class="g-col-12 g-col-sm-4"
        label="How long to wait"
        mono
        placeholder="10s"
        :fixed="way.fixed.directory_timeout"
        :wrong="fields.directory_timeout"
      />
      <AreaField
        v-model="draft.directory_ca_certificate"
        class="g-col-12"
        label="Certificate authority"
        mono
        lines
        rows="3"
        placeholder="-----BEGIN CERTIFICATE-----"
        help="For a directory whose certificate comes from an authority of your own."
        :fixed="way.fixed.directory_ca_certificate"
        :wrong="fields.directory_ca_certificate"
      />
      <BaseTick
        v-model="startTLS"
        class="g-col-12"
        label="StartTLS, for an address that begins with ldap://"
        :fixed="way.fixed.directory_start_tls"
      />
      <BaseTick
        v-model="unchecked"
        class="g-col-12"
        label="Do not check its certificate"
        about="Anybody on the network could then pose as the directory and collect passwords. Give the authority above instead."
        :fixed="way.fixed.directory_insecure_skip_verify"
      />
    </template>
  </WayPage>
</template>

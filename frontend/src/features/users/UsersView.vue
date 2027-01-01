<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import PageHeader from "@/components/PageHeader.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import RoleChip from "@/components/RoleChip.vue";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { SOURCES } from "@/content/sources";
import { getUsers, lockedUntil, waysIn, type User } from "@/features/users/api";
import AddUser from "@/features/users/components/AddUser.vue";
import { useSessionStore } from "@/stores/session";
import { pageOf } from "@/utils/pages";
import { ago } from "@/utils/time";
import { capital, listed } from "@/utils/words";

const session = useSessionStore();
const now = useNow();

const users = useLoad(getUsers);
const ways = useLoad(waysIn);
onMounted(() => Promise.all([users.load(), ways.load()]));

function seen(user: User): string {
  if (user.id === session.me?.id) return "Now";
  return user.last_sign_in_at ? capital(ago(new Date(user.last_sign_in_at), now.value)) : "Not yet";
}

const adding = ref(false);
</script>

<template>
  <PageHeader title="Users" lead="Who can sign in here, and what they can do.">
    <button type="button" class="btn btn-primary" @click="adding = true">Add user</button>
  </PageHeader>
  <BaseLoaded v-slot="{ data }" :of="users" what="the users">
    <BaseTile>
      <ul class="nb-rows">
        <BaseRow
          v-for="user in data"
          :key="user.id"
          :name="user.username"
          :to="pageOf('settings-user', { id: user.id, name: user.username })"
        >
          <template #picture><PersonPicture :role="user.role" :off="user.disabled" /></template>
          <template #chip>
            <BaseChip v-if="user.id === session.me?.id">You</BaseChip>
            <BaseChip v-if="lockedUntil(user, now)" tone="warning" icon="lock-fill">Locked</BaseChip>
            <BaseChip v-if="user.disabled || !user.role">Can’t sign in</BaseChip>
          </template>
          {{ [user.full_name, user.email].filter(Boolean).join(", ") }}
          <template #end>
            <RoleChip :role="user.role" class="d-none d-sm-inline-flex" />
            <span class="nb-when d-none d-lg-block">
              <span class="visually-hidden">Last signed in: </span>{{ seen(user) }}
            </span>
          </template>
        </BaseRow>
      </ul>
    </BaseTile>
    <BaseNote v-if="ways.data.value?.length" icon="info-circle">
      People who come from {{ listed(ways.data.value.map((way) => SOURCES[way])) }} are added the first time they sign
      in. <RouterLink class="nb-link" :to="{ name: 'settings-sign-in' }">Sign-in</RouterLink> says who may.
    </BaseNote>
  </BaseLoaded>
  <AddUser
    v-if="adding"
    :directory="ways.data.value?.includes('directory')"
    @close="adding = false"
    @added="users.load"
  />
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import PageHeader from "@/components/PageHeader.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import RoleChip from "@/components/RoleChip.vue";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { getUsers, lockedUntil, type User } from "@/features/users/api";
import AddUser from "@/features/users/components/AddUser.vue";
import { useSessionStore } from "@/stores/session";
import { ago } from "@/utils/time";
import { capital } from "@/utils/words";

const session = useSessionStore();
const now = useNow();

const users = useLoad(getUsers);
onMounted(users.load);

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
          :to="{ name: 'settings-user', params: { id: user.id } }"
        >
          <template #picture><PersonPicture :role="user.role" :off="user.disabled" /></template>
          <template #chip>
            <BaseChip v-if="user.id === session.me?.id">You</BaseChip>
            <BaseChip v-if="lockedUntil(user, now)" tone="warning" icon="lock-fill">Locked</BaseChip>
            <BaseChip v-if="user.disabled">Can’t sign in</BaseChip>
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
  </BaseLoaded>
  <AddUser v-if="adding" @close="adding = false" @added="users.load" />
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";

import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useItsName } from "@/composables/useItsName";
import { useLoad } from "@/composables/useLoad";
import { getUser } from "@/features/users/api";
import UserDetail from "@/features/users/components/UserDetail.vue";

const props = defineProps<{ id: number }>();

const user = useLoad(() => getUser(props.id));
onMounted(user.load);
useItsName(props.id, () => user.data.value?.username);
</script>

<template>
  <PageBack :to="{ name: 'settings-users' }">Users</PageBack>
  <BaseLoaded v-slot="{ data }" :of="user" what="the user">
    <UserDetail :user="data" @changed="user.load" />
  </BaseLoaded>
</template>

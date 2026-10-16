<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";
import { useRoute, useRouter } from "vue-router";

import { useAsked } from "@/composables/useAsked";
import { useLoad } from "@/composables/useLoad";
import { getEntries } from "@/features/entries/api";
import type { Fleet, Stranger } from "@/features/machines/api";
import AddAsked from "@/features/machines/components/AddAsked.vue";
import AddMachine from "@/features/machines/components/AddMachine.vue";
import AddSeveral from "@/features/machines/components/AddSeveral.vue";
import { getNetworks } from "@/features/networks/api";
import { pathOf } from "@/utils/slug";

// Adds machines. How is in the address, for others to lead there: one by itself (add), or by the MAC that it asked with, all
// that asked (asked), or a list (several). They can come with the group that they are to be in.
const props = defineProps<{ fleet: Fleet; strangers: Stranger[] }>();
const emit = defineEmits<{ added: [] }>();

const route = useRoute();
const router = useRouter();
const how = useAsked("add");
const { value: into } = useAsked("group");
const group = props.fleet.groups.find(({ name }) => pathOf(name) === into)?.id ?? 0;

const networks = useLoad(getNetworks);
const entries = useLoad(getEntries);
onMounted(() => Promise.all([networks.load(), entries.load()]));

// Whoever names them must not have the list change under their hands.
const strangers = [...props.strangers];
const close = (): void => void router.replace({ query: { ...route.query, add: undefined, group: undefined } });
function added(): void {
  emit("added");
  close();
}
if (how.value === "asked" && !strangers.length) void router.replace({ query: { asked: null } });
</script>

<template>
  <AddSeveral
    v-if="how === 'several'"
    :fleet="fleet"
    :networks="networks"
    :entries="entries"
    :group="group"
    @close="close"
    @added="added"
  />
  <AddAsked
    v-else-if="how === 'asked' && strangers.length > 1"
    :strangers="strangers"
    :fleet="fleet"
    :networks="networks"
    :entries="entries"
    :group="group"
    @close="close"
    @added="added"
  />
  <AddMachine
    v-else
    :fleet="fleet"
    :networks="networks"
    :entries="entries"
    :strangers="strangers"
    :mac="how === 'asked' ? strangers[0]?.mac : how"
    :group="group"
    @close="close"
    @added="added"
  />
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import CannotDelete from "@/components/CannotDelete.vue";
import type { EntryInFull } from "@/features/entries/api";
import { pageOf } from "@/utils/pages";
import { capital, count, listed } from "@/utils/words";

// Why an entry stays, or something that has one: groups are set to it, and machines boot it. When it is one group, that is
// where to change it.
const props = defineProps<{ entry: Pick<EntryInFull, "name" | "groups" | "machines">; title?: string }>();
defineEmits<{ close: [] }>();

const only = computed(() => (props.entry.groups.length === 1 ? props.entry.groups[0] : undefined));

const lead = computed(() => {
  const { groups, machines } = props.entry;
  const some = (n: number, one: string): string => (n === 1 ? `one ${one}` : count(n, one));
  const its = only.value && machines.every(({ group_id }) => group_id === only.value?.id) ? "its " : "";
  const who = [
    ...(groups.length ? [some(groups.length, "group")] : []),
    ...(machines.length ? [its + some(machines.length, "machine")] : []),
  ];
  return groups.length + machines.length === 1
    ? `${capital(listed(who))} boots it. Give it something else first.`
    : `${capital(listed(who))} boot it. Give them something else first.`;
});
</script>

<template>
  <CannotDelete
    :title="title ?? `${entry.name} can’t be deleted yet`"
    :lead="lead"
    :machines="entry.machines"
    :groups="entry.groups"
    @close="$emit('close')"
  >
    <template v-if="only" #foot>
      <RouterLink class="btn btn-primary" :to="pageOf('group', only)">Open the group</RouterLink>
    </template>
  </CannotDelete>
</template>

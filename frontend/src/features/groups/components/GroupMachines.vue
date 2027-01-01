<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from "vue";

import type { Machine } from "@/api/types";
import BaseApp from "@/components/BaseApp.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseTile from "@/components/BaseTile.vue";
import MachineApp from "@/components/MachineApp.vue";
import type { GroupInFull } from "@/features/groups/api";
import { useSessionStore } from "@/stores/session";
import { pathOf } from "@/utils/slug";

// The machines of a group, as each is doing. Of very many it shows the first at first, so that the page stays quick, and the
// rest once somebody wants them.
const props = defineProps<{ group: GroupInFull }>();

const session = useSessionStore();
const may = computed(() => session.can("operator"));

// With network boot off each starts from its own disk, and that is said of those that would need no word otherwise.
const machines = computed(() =>
  props.group.machines.map((one): Machine =>
    props.group.paused && one.state === "installed" ? { ...one, state: "own_disk" } : one,
  ),
);

const MANY = 60;
const AT_FIRST = 24;
const all = ref(false);
const shown = computed(() =>
  machines.value.slice(0, all.value || machines.value.length <= MANY ? undefined : AT_FIRST),
);
const hidden = computed(() => machines.value.length - shown.value.length);

// The button goes with that, so the keyboard goes on to the first that came in its place.
const list = useTemplateRef<HTMLElement>("list");
async function showAll(): Promise<void> {
  all.value = true;
  await nextTick();
  (list.value?.children[AT_FIRST] as HTMLElement | undefined)?.focus();
}
</script>

<template>
  <BaseTile title="Its machines">
    <template v-if="may && machines.length" #end>
      <RouterLink :to="{ name: 'machines', query: { pick: pathOf(group.name) } }">Move some out</RouterLink>
    </template>
    <p v-if="!machines.length" class="text-body-secondary">
      Nobody yet.
      <template v-if="may">
        <RouterLink class="nb-link" :to="{ name: 'machines', query: { pick: null } }">
          Choose this group for a machine</RouterLink
        >, and its icon is here.
      </template>
    </p>
    <div v-if="machines.length || may" ref="list" class="nb-apps">
      <MachineApp v-for="machine in shown" :key="machine.id" :machine="machine" />
      <BaseApp v-if="hidden" button name="and more" @click="showAll">
        <span class="nb-ico nb-ico-more">+{{ hidden.toLocaleString("en-US") }}</span>
      </BaseApp>
      <BaseApp v-if="may" name="Add one" :to="{ name: 'machines', query: { add: null, group: pathOf(group.name) } }">
        <BasePicture icon="plus-lg" none />
      </BaseApp>
    </div>
  </BaseTile>
</template>

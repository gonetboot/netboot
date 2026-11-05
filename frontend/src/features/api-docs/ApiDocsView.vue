<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { useRoute, type RouteLocationRaw } from "vue-router";

import BasePills from "@/components/BasePills.vue";
import BaseTile from "@/components/BaseTile.vue";
import PageHeader from "@/components/PageHeader.vue";
import { nameOf } from "@/features/api-docs/commands";
import DocsBlock from "@/features/api-docs/components/DocsBlock.vue";
import TryRequest from "@/features/api-docs/components/TryRequest.vue";
import { useSentBy } from "@/features/api-docs/composables/useSentBy";
import { reference, type Example } from "@/features/api-docs/reference";

// All that a script can ask this server, one chapter at a time. Its examples have the address in them that the page came
// from, so that they work as they are.
const server = location.origin;
const chapters = reference(server);

const route = useRoute();
const chapter = computed(() => chapters.find(({ id }) => id === route.query.about) ?? chapters[0]!);
const to = (id: string): RouteLocationRaw => ({
  name: "settings-api",
  query: id === chapters[0]!.id ? {} : { about: id },
});
const pills = computed(() => chapters.map(({ id, name }) => ({ name, to: to(id), on: id === chapter.value.id })));

// find is where something in the reference is, by the title that it stands under.
function find(id: string): RouteLocationRaw {
  const has = chapters.find((one) => one.id === id || one.tiles.some((tile) => tile.id === id))!;
  return has.id === id ? to(id) : { ...(to(has.id) as object), hash: `#${id}` };
}
const named = (example: Example): string => nameOf(example, chapters);

const sentBy = useSentBy();
const looksAt = ref("");
</script>

<template>
  <PageHeader title="API docs" lead="Whatever these pages do, a script or Ansible can do as well.">
    <RouterLink class="btn btn-primary" :to="{ name: 'settings-tokens' }">API tokens</RouterLink>
  </PageHeader>
  <div class="nb-over-list nb-over-list-row">
    <BasePills label="What it is about" :pills="pills" />
  </div>
  <BaseTile v-for="(tile, i) in chapter.tiles" :id="tile.id" :key="`${chapter.id}-${i}`" :title="tile.title">
    <div class="nb-docs">
      <DocsBlock
        v-for="(block, j) in tile.blocks"
        :key="j"
        v-model:sent-by="sentBy"
        :block="block"
        :server="server"
        :find="find"
        :named="named"
        @look="looksAt = $event"
      />
    </div>
  </BaseTile>
  <TryRequest v-if="looksAt" :path="looksAt" @close="looksAt = ''" />
</template>

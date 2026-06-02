<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseSegments, { type Segment } from "@/components/BaseSegments.vue";
import BaseTile from "@/components/BaseTile.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useAsked } from "@/composables/useAsked";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { getSnippets, getTemplates } from "@/features/templates/api";
import AddSnippet from "@/features/templates/components/AddSnippet.vue";
import AddTemplate from "@/features/templates/components/AddTemplate.vue";
import NoTemplates from "@/features/templates/components/NoTemplates.vue";
import SnippetRow from "@/features/templates/components/SnippetRow.vue";
import StartersWindow from "@/features/templates/components/StartersWindow.vue";
import TemplateCard from "@/features/templates/components/TemplateCard.vue";
import { useSessionStore } from "@/stores/session";

const session = useSessionStore();
const may = computed(() => session.can("operator"));

type Show = "templates" | "snippets";
const asked = useAsked("show");
const show = computed({
  get: (): Show => (asked.value === "snippets" ? "snippets" : "templates"),
  set: (now) => (asked.value = now === "snippets" ? now : ""),
});
const segments: Segment<Show>[] = [
  { value: "templates", name: "Templates" },
  { value: "snippets", name: "Snippets" },
];

const templates = useLoad(getTemplates);
const snippets = useLoad(getSnippets);
const load = (): Promise<void> => (show.value === "snippets" ? snippets : templates).load();
watch(show, load, { immediate: true });
useKeepUp(load, 10);

const open = ref<"add" | "starters" | null>(null);
</script>

<template>
  <PageHeader title="Templates" lead="The answers installers ask for, so that nobody has to sit at the screen." find>
    <template #tools><BaseSegments v-model="show" label="What to show" :segments="segments" /></template>
    <template v-if="may">
      <button type="button" class="btn btn-tile" @click="open = 'starters'">Starter files</button>
      <button type="button" class="btn btn-primary" @click="open = 'add'">
        {{ show === "snippets" ? "Add snippet" : "Add template" }}
      </button>
    </template>
  </PageHeader>
  <BaseLoaded v-if="show === 'templates'" v-slot="{ data }" :of="templates" what="the templates">
    <ul v-if="data.length" class="nb-docs">
      <TemplateCard v-for="template in data" :key="template.id" :template="template" />
    </ul>
    <NoTemplates v-else :may="may" @added="templates.load" @write="open = 'add'" />
  </BaseLoaded>
  <BaseLoaded v-else v-slot="{ data }" :of="snippets" what="the snippets">
    <BaseTile v-if="data.length" title="Snippets" note="Pieces that several templates share, written once">
      <ul class="nb-rows nb-rows-tight">
        <SnippetRow v-for="snippet in data" :key="snippet.id" :snippet="snippet" />
      </ul>
    </BaseTile>
    <BaseEmptyState v-else icon="puzzle" title="No snippets yet">
      A snippet is a piece that several templates share, such as one that puts in the keys that may sign in. It is
      written once, and each includes it.
      <template v-if="may" #acts>
        <button type="button" class="btn btn-primary" @click="open = 'add'">Add snippet</button>
      </template>
    </BaseEmptyState>
  </BaseLoaded>
  <StartersWindow v-if="open === 'starters'" @close="open = null" @changed="load" />
  <AddSnippet v-else-if="open === 'add' && show === 'snippets'" @close="open = null" />
  <AddTemplate v-else-if="open === 'add'" @close="open = null" />
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useTemplateRef } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import MenuItem from "@/components/MenuItem.vue";
import { useCopy } from "@/composables/useCopy";
import { readText, type SnippetInFull } from "@/features/templates/api";
import ChecksPane from "@/features/templates/components/ChecksPane.vue";
import FileDetail from "@/features/templates/components/FileDetail.vue";
import FileTile from "@/features/templates/components/FileTile.vue";
import IncluderRow from "@/features/templates/components/IncluderRow.vue";
import { useWhileWriting } from "@/features/templates/composables/useWhileWriting";
import { useWriting } from "@/features/templates/composables/useWriting";
import { included, lineOf, whoIncludes } from "@/features/templates/words";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";
import { sentence } from "@/utils/words";

// A piece that several files share, and beside it which these are.
const props = defineProps<{ snippet: SnippetInFull; read: () => Promise<void> }>();
const emit = defineEmits<{ saved: [snippet: SnippetInFull] }>();

const writing = useWriting(
  "snippet",
  () => props.snippet,
  (saved) => emit("saved", saved),
  props.read,
);
const { draft } = writing;
const session = useSessionStore();
const tile = useTemplateRef("tile");
const beside = useTemplateRef("beside");

const about = computed(() => {
  const { comment } = props.snippet;
  return `${comment ? `${sentence(comment)} ` : ""}${included(props.snippet)}.`;
});

// Whatever it is for, it is a piece of such a file and not a whole one, in which nothing has to be there.
const reading = useWhileWriting([() => draft.value.body], (signal) => readText("any", draft.value.body, signal));
const problems = computed(() => reading.answer.value?.problems);

const line = computed(() => lineOf(props.snippet.name));
const toasts = useToastsStore();
const { copy, copied } = useCopy();
async function copyLine(): Promise<void> {
  await copy(line.value);
  if (copied.value) toasts.done("The line is copied.", line.value);
}
</script>

<template>
  <FileDetail kind="snippet" :file="snippet" :about="about" :writing="writing">
    <template v-if="!snippet.for_windows" #menu>
      <MenuItem icon="copy" @click="copyLine">Copy the line that includes it</MenuItem>
    </template>
    <div class="nb-bench">
      <FileTile
        ref="tile"
        :writing="writing"
        :saved-at="snippet.updated_at"
        :problems="problems"
        :fixed="!session.can('operator')"
        @problems="beside?.focus()"
      />
      <aside ref="beside" class="nb-stack nb-beside" tabindex="-1" aria-label="Beside the file">
        <BaseTile v-if="problems?.length || reading.error.value" title="Checks">
          <ChecksPane
            :problems="problems"
            :error="reading.error.value"
            @go-to="(to, keyboard) => tile?.goTo(to, keyboard)"
          />
        </BaseTile>
        <BaseTile
          :title="snippet.for_windows ? 'Who runs it' : 'Who includes it'"
          :note="whoIncludes(snippet.included_by)"
        >
          <ul v-if="snippet.included_by.length" class="nb-rows nb-rows-tight">
            <IncluderRow v-for="by in snippet.included_by" :key="`${by.kind} ${by.id}`" :by="by" />
          </ul>
          <p v-else class="text-body-secondary">Nothing yet.</p>
          <p v-if="snippet.for_windows" class="nb-soft mt-3">
            Windows PE runs it by itself, for every Windows that has an answer file. No file has to include it.
          </p>
          <div v-else class="nb-soft mt-3">
            <p class="form-label">In a template, write</p>
            <code>{{ line }}</code>
          </div>
        </BaseTile>
      </aside>
    </div>
  </FileDetail>
</template>

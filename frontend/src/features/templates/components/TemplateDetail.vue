<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef, watch } from "vue";

import BaseSegments, { type Segment } from "@/components/BaseSegments.vue";
import { useLoad } from "@/composables/useLoad";
import { FORMATS, readBy, type Format } from "@/content/formats";
import { getFormat, getSnippets, readText, type Edit, type TemplateInFull } from "@/features/templates/api";
import ChecksPane from "@/features/templates/components/ChecksPane.vue";
import DirectivesPane from "@/features/templates/components/DirectivesPane.vue";
import FileDetail from "@/features/templates/components/FileDetail.vue";
import PreviewPane from "@/features/templates/components/PreviewPane.vue";
import { usePlacing } from "@/features/templates/composables/usePlacing";
import { useWhileWriting } from "@/features/templates/composables/useWhileWriting";
import { useWriting } from "@/features/templates/composables/useWriting";
import { lineOf, uses } from "@/features/templates/words";
import { useSessionStore } from "@/stores/session";

// An answer file, and beside it what can go into it, what is wrong with it, and what a machine would be sent.
const props = defineProps<{ template: TemplateInFull; read: () => Promise<void> }>();
const emit = defineEmits<{ saved: [template: TemplateInFull] }>();

const session = useSessionStore();
const may = computed(() => session.can("operator"));

const writing = useWriting(
  "template",
  () => props.template,
  (saved) => emit("saved", saved),
  props.read,
);
const { draft } = writing;
const detail = useTemplateRef("detail");
const tile = computed(() => detail.value?.tile);

// ---- what is known of its format, and what is found in the text

const format = useLoad(() => getFormat(draft.value.format));
watch(() => draft.value.format, format.load, { immediate: true });

const snippets = useLoad(getSnippets);
onMounted(snippets.load);
const offered = computed(() => {
  const its = draft.value.format as Format;
  if (FORMATS[its].nests) return [];
  return (snippets.data.value ?? []).filter(({ format: other }) => other === its || other === "any");
});

const reading = useWhileWriting([() => draft.value.body, () => draft.value.format], (signal) =>
  readText(draft.value.format, draft.value.body, signal),
);
const problems = computed(() => reading.answer.value?.problems);

// ---- what goes into it

function put(edit: Edit): void {
  tile.value?.put(edit);
  void reading.ask(); // nobody is writing, so there is nothing to wait for
}
const placing = usePlacing(() => draft.value, { put, show: (line) => tile.value?.show(line) });
const goTo = (line: number, keyboard: boolean): void => tile.value?.goTo(line, keyboard);

type Beside = "directives" | "checks" | "preview";
const beside = ref<Beside>("directives");
const segments = computed((): Segment<Beside>[] => [
  { value: "directives", name: "Directives" },
  { value: "checks", name: "Checks", count: problems.value?.length },
  ...(may.value ? [{ value: "preview" as const, name: "Preview" }] : []),
]);
</script>

<template>
  <FileDetail
    ref="detail"
    kind="template"
    :file="template"
    :about="`${readBy(template.format, template.system)}. ${uses(template)}.`"
    :writing="writing"
    :problems="problems"
    :wide="beside === 'preview'"
    @problems="beside = 'checks'"
  >
    <section class="card nb-help">
      <BaseSegments v-model="beside" label="What to show beside the file" :segments="segments" />
      <DirectivesPane
        v-if="beside === 'directives'"
        :format="format"
        :snippets="offered"
        :lines="reading.answer.value?.lines"
        :may="may"
        :placing="placing"
        @go-to="goTo"
        @include="(name) => tile?.insert(lineOf(name))"
      />
      <ChecksPane
        v-else-if="beside === 'checks'"
        :problems="problems"
        :error="reading.error.value"
        :known="!!format.data.value?.sections.length"
        :may="may"
        @go-to="goTo"
        @mend="placing.add"
      />
      <PreviewPane v-else :template="template" :written="draft" @go-to="goTo" />
    </section>
  </FileDetail>
</template>

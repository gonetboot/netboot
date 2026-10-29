<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import MenuItem from "@/components/MenuItem.vue";
import { readBy } from "@/content/formats";
import type { TemplateInFull } from "@/features/templates/api";
import FileDetail from "@/features/templates/components/FileDetail.vue";
import FileInParts from "@/features/templates/components/FileInParts.vue";
import { useAnswerFile } from "@/features/templates/composables/useAnswerFile";
import { useWriting } from "@/features/templates/composables/useWriting";
import { usesFor } from "@/features/templates/words";
import { useSessionStore } from "@/stores/session";
import { inWords } from "@/utils/words";

// An answer file: what it is, and the file itself with all that it can say.
const props = defineProps<{ template: TemplateInFull; read: () => Promise<void> }>();
const emit = defineEmits<{ saved: [template: TemplateInFull] }>();
const session = useSessionStore();

const writing = useWriting(
  "template",
  () => props.template,
  (saved) => emit("saved", saved),
  props.read,
);
const { draft, saved } = writing;
const file = useAnswerFile(draft, () => saved.value.body);

// What somebody has just chosen is saved with all else, and does not come back once they have undone it.
const page = {
  ...writing,
  async save(): Promise<void> {
    await file.settled();
    await writing.save();
  },
  undo(): void {
    writing.undo();
    file.replaced();
  },
};

const stops = computed(() => file.known.value?.reading.problems.filter((problem) => problem.stops).length ?? 0);
const whole = ref(false);
</script>

<template>
  <FileDetail
    kind="template"
    low
    :file="template"
    :about="`${readBy(template.format, template.system)}. ${usesFor(template)}.`"
    :writing="page"
  >
    <template #menu>
      <MenuItem :icon="whole ? 'arrows-collapse' : 'arrows-expand'" @click="whole = !whole">
        {{ whole ? "Fold the notes" : "Show every line" }}
      </MenuItem>
    </template>
    <FileInParts :template="template" :writing="page" :file="file" :may="session.can('operator')" :whole="whole" />
    <template v-if="stops" #also
      >, and {{ inWords(stops) }} {{ stops === 1 ? "thing" : "things" }} would stop the installer</template
    >
  </FileDetail>
</template>

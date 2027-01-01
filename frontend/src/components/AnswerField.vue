<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { AnswerFile, BootEntry, ItsFile } from "@/api/types";
import BasePicture from "@/components/BasePicture.vue";
import SelectField from "@/components/SelectField.vue";
import SheetPicture from "@/components/SheetPicture.vue";
import type { Load } from "@/composables/useLoad";
import { pictureFor } from "@/utils/answers";
import { pageOf } from "@/utils/pages";

// Which file answers what an installer would ask. The first choice is to name none here (0), and what that is called is for
// whoever draws this to say (none), and so is which file there is then, whoever has named it (its). An installer reads only
// its own format, so those that are in it come first where it is known what is booted (entry).
const props = defineProps<{
  files: Load<AnswerFile[]>;
  saved?: AnswerFile | null; // which is there before the others are known
  none: string;
  its?: Omit<ItsFile, "from"> | null;
  entry?: Pick<BootEntry, "name" | "icon" | "reads">;
  help?: string;
  stay?: boolean; // nothing leads away from here
  wrong?: string;
}>();
const chosen = defineModel<number>({ required: true });

const known = computed(() => props.files.data.value ?? (props.saved ? [props.saved] : []));
const options = computed(() => [
  { value: 0, name: props.none },
  ...known.value.map(({ id, name, format }) => ({
    value: id,
    name,
    under: props.entry?.reads && props.entry.reads !== format ? "For other installers" : undefined,
  })),
]);

const cannot = computed(() => props.its?.wrong && `${props.its.wrong} Nothing is installed until that is another one.`);
const says = computed(() =>
  props.entry?.reads === null ? `${props.entry.name} takes no answer file, so it only starts.` : (props.help ?? ""),
);
</script>

<template>
  <div>
    <div class="nb-with">
      <SheetPicture v-if="its" :system="pictureFor(its, entry?.icon)" />
      <BasePicture v-else icon="slash-lg" none size="sm" />
      <SelectField
        v-model="chosen"
        label="Answer file"
        :options="options"
        :wrong="wrong || files.error.value || cannot || ''"
      />
    </div>
    <p v-if="says || (its && !stay)" class="form-text">
      {{ says }}
      <RouterLink v-if="its && !stay" class="nb-link" :to="pageOf('template', its)"> Open {{ its.name }} </RouterLink>
    </p>
  </div>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import BootChoice from "@/components/BootChoice.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import type { State } from "@/content/states";
import { getEntries } from "@/features/entries/api";
import { addGroup } from "@/features/groups/api";
import { requestOf } from "@/features/groups/draft";
import { EACH_DECIDES } from "@/features/groups/words";
import { useToastsStore } from "@/stores/toasts";

const emit = defineEmits<{ close: []; added: [] }>();

const toasts = useToastsStore();

const entries = useLoad(getEntries);
onMounted(entries.load);

const draft = ref({ name: "", description: "", boot_entry_id: 0 });

const { run, busy, error, fields } = useAction(async () => {
  const group = await addGroup(requestOf(draft.value));
  toasts.done(`${group.name} is added.`, "It has a folder on this page, and is empty until you move machines into it.");
  emit("added");
  emit("close");
});

// ---- what it will be, with a few machines to see it by

const chosen = computed(() => entries.data.value?.find(({ id }) => id === draft.value.boot_entry_id));
const some = computed(() =>
  [1, 2, 3].map((id) => ({
    id,
    state: (chosen.value ? "ready" : "nothing") as State,
    icon: chosen.value?.icon ?? "",
    percent: 0,
  })),
);
const says = computed(() => {
  if (!chosen.value) return "Each of its machines boots what it is set to itself.";
  const { name, installs, lacks } = chosen.value;
  return `Its machines ${installs ? "install" : "start"} ${name}${lacks.length ? ", once that is finished" : ""}.`;
});
</script>

<template>
  <MakeWindow
    title="Add a group"
    :name="draft.name || 'A new group'"
    :says="says"
    act="Add group"
    :busy="busy"
    :error="Object.keys(fields).length ? '' : error"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><FolderPicture :machines="some" /></template>
    <div class="nb-form grid">
      <BaseField
        v-model="draft.name"
        class="g-col-12 g-col-sm-6"
        label="Name"
        autocapitalize="words"
        autofocus
        :wrong="fields.name"
      />
      <BaseField
        v-model="draft.description"
        class="g-col-12 g-col-sm-6"
        label="Description"
        optional="optional"
        placeholder="What they have in common"
        autocapitalize="sentences"
        :wrong="fields.description"
      />
    </div>
    <BootChoice
      v-model="draft.boot_entry_id"
      label="What they boot"
      :none="EACH_DECIDES"
      :entries="entries"
      :wrong="fields.boot_entry_id"
    />
  </MakeWindow>
</template>

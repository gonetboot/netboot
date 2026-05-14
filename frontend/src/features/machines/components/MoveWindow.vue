<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import PictureChoice from "@/components/PictureChoice.vue";
import { useAction } from "@/composables/useAction";
import { addGroup } from "@/features/groups/api";
import { setGroup, type Fleet, type Listed } from "@/features/machines/api";
import { spokenOf } from "@/features/machines/words";
import { useToastsStore } from "@/stores/toasts";
import { count } from "@/utils/words";

// Moves the machines that somebody has picked into a group, which can be a new one, or out of theirs.
const props = defineProps<{ machines: Listed[]; fleet: Fleet }>();
const emit = defineEmits<{ close: []; changed: [] }>();

const toasts = useToastsStore();

const NONE = 0;
const NEW = -1;
const NOT_YET = -2;
const choices = computed(() => [
  ...props.fleet.groups.map(({ id, name }) => {
    const machines = props.fleet.items.filter(({ group_id }) => group_id === id);
    return { value: id, name, says: count(machines.length, "machine"), machines };
  }),
  { value: NONE, name: "No group", icon: "slash-lg" },
  { value: NEW, name: "A new one", icon: "plus-lg" },
]);

// Where all of them are is chosen, and there is nothing to do until that changes.
const now = props.machines.every(({ group_id }) => group_id === props.machines[0]!.group_id)
  ? (props.machines[0]!.group_id ?? NONE)
  : NOT_YET;
const chosen = ref(now);
const name = ref("");
const off = computed(() => chosen.value === now || (chosen.value === NEW && !name.value.trim()));

const them = computed(() => spokenOf(props.machines));
const { run, busy, error, fields } = useAction(async () => {
  if (chosen.value === NEW) {
    // It is there from now on, whatever becomes of the machines, and must not be made twice.
    const made = await addGroup({ name: name.value });
    emit("changed");
    chosen.value = made.id;
  }
  await setGroup(
    props.machines.map(({ id }) => id),
    chosen.value || null,
  );
  const to = props.fleet.groups.find(({ id }) => id === chosen.value)?.name ?? name.value;
  const are = them.value.one ? "is" : "are";
  if (chosen.value) toasts.done(`${them.value.name} ${are} in ${to}.`);
  else toasts.done(`${them.value.name} ${are} in no group.`);
});
async function move(): Promise<void> {
  const done = await run();
  emit("changed");
  if (done) emit("close");
}
</script>

<template>
  <BaseWindow
    class="nb-window-md"
    :title="`Move ${them.name} to a group`"
    :lead="
      them.one
        ? 'It takes what the group boots, unless it names its own.'
        : 'They take what the group boots, unless they name their own.'
    "
    :stay="busy"
    @close="emit('close')"
  >
    <form id="move" class="nb-form" novalidate @submit.prevent="off || move()">
      <BaseNote v-if="error && !fields.name" tone="danger" role="alert">{{ error }}</BaseNote>
      <PictureChoice v-slot="{ choice }" v-model="chosen" label="Group" bare :choices="choices">
        <BasePicture v-if="'icon' in choice" :icon="choice.icon" none />
        <FolderPicture v-else :machines="choice.machines" size="sm" />
      </PictureChoice>
      <BaseField
        v-if="chosen === NEW"
        v-model="name"
        label="Name of the new group"
        autocapitalize="words"
        :wrong="fields.name"
        help="What its machines boot is set on its own page."
      />
    </form>
    <template #foot>
      <button type="button" class="btn btn-soft" :disabled="busy" @click="emit('close')">Cancel</button>
      <button type="submit" form="move" class="btn btn-primary" :disabled="off || busy">
        Move {{ them.one ? "it" : "them" }}
      </button>
    </template>
  </BaseWindow>
</template>

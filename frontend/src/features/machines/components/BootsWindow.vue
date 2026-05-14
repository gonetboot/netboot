<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import type { BootEntry } from "@/api/types";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import BootChoice from "@/components/BootChoice.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import { useAction } from "@/composables/useAction";
import type { Load } from "@/composables/useLoad";
import { setEntry, type Fleet, type GroupOfThem, type Listed } from "@/features/machines/api";
import { asTheirGroups, spokenOf } from "@/features/machines/words";
import { useToastsStore } from "@/stores/toasts";

// Sets what the machines boot that somebody has picked. They do so the next time they are asked to.
const props = defineProps<{ machines: Listed[]; fleet: Fleet; entries: Load<BootEntry[]> }>();
const emit = defineEmits<{ close: []; changed: [] }>();

const toasts = useToastsStore();

const groupOf = ({ group_id }: Listed): GroupOfThem | undefined => props.fleet.groups.find(({ id }) => id === group_id);
const groups = computed(() => [...new Set(props.machines.map(groupOf).filter((group) => !!group))]);
const inThem = computed(() =>
  props.fleet.items.filter(({ group_id }) => groups.value.some(({ id }) => id === group_id)),
);

// What all of them boot already is chosen, where that is the same and not their groups' doing.
const alike = new Set(
  props.machines.map((machine) => {
    const own = machine.boot_entry_id ?? 0;
    return own === groupOf(machine)?.boot_entry?.id ? 0 : own;
  }),
);
const chosen = ref(alike.size === 1 ? [...alike][0]! : 0);

const them = computed(() => spokenOf(props.machines));
const { run, busy, error } = useAction(async () => {
  const { machines } = props;
  const { one, name } = them.value;
  const entry = props.entries.data.value?.find(({ id }) => id === chosen.value);
  await setEntry(
    machines.map(({ id }) => id),
    chosen.value || null,
  );
  const theirGroups = one ? "what its group does" : "what their groups do";
  const what = entry?.name ?? (groups.value.length ? theirGroups : "nothing");
  const waiting = machines.some(({ state }) => state === "ready"); // for its next boot, which is another one now
  toasts.done(
    `${name} ${one ? "boots" : "boot"} ${what}.`,
    waiting ? undefined : "Nothing happens until you ask for it.",
  );
});
async function set(): Promise<void> {
  const done = await run();
  emit("changed");
  if (done) emit("close");
}
</script>

<template>
  <BaseWindow
    class="nb-window-wide"
    :title="`What should ${them.one ? them.name : 'they'} boot?`"
    :lead="`For ${them.names}. ${them.one ? 'It installs' : 'They install'} it the next time you ask ${them.one ? 'it' : 'them'} to.`"
    :stay="busy"
    @close="emit('close')"
  >
    <BaseNote v-if="error" tone="danger" role="alert">{{ error }}</BaseNote>
    <BootChoice v-model="chosen" label="Boots into" bare :none="asTheirGroups(groups)" :entries="entries">
      <template #none>
        <FolderPicture v-if="groups.length" :machines="inThem" size="sm" />
        <BasePicture v-else icon="slash-lg" none />
      </template>
    </BootChoice>
    <template #foot>
      <button type="button" class="btn btn-soft" :disabled="busy" @click="emit('close')">Cancel</button>
      <button type="button" class="btn btn-primary" :disabled="busy" @click="set">Set it for {{ them.name }}</button>
    </template>
  </BaseWindow>
</template>

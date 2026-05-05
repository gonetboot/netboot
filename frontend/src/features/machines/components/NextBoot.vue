<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import PictureChoice from "@/components/PictureChoice.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { MachineInFull } from "@/features/machines/api";
import { useAtOnce } from "@/features/machines/composables/useAtOnce";
import { nextOf } from "@/features/machines/words";
import { useSessionStore } from "@/stores/session";

// Whether a machine starts from its own disk the next time that it boots, or what it is set to. Choosing that wipes the
// disk where it installs something, so it is asked about first (ask), and shown as chosen for as long as that is (asking).
const props = defineProps<{ machine: MachineInFull; why?: string; asking: boolean }>(); // why nothing would come of it
const emit = defineEmits<{ ask: []; changed: [] }>();

const session = useSessionStore();
const { ask, busy } = useAtOnce(() => emit("changed"));

// One that was asked to install when its group was switched off does that as soon as the group is on again. That has to be
// seen here, and can be taken back.
const waits = computed(() => !!props.machine.group?.paused && props.machine.next_boot === "system");
const next = computed(() => (waits.value ? "system" : nextOf(props.machine)));

const choices = computed(() => {
  const { system, installs, state, group } = props.machine;
  const own = {
    value: "own_disk",
    name: "Starts from its own disk",
    says: next.value === "system" ? "Nothing is installed." : "As it does now.",
  };
  if (state === "silent" && next.value === "own_disk") own.says = "Its installer does not begin a second time.";
  const other = installs
    ? { name: `Installs ${system}`, says: "Over everything on its disk, once. Then its own disk again." }
    : { name: `Boots ${system}`, says: "Once, and its own disk after that." };
  if (waits.value) other.says = `Once network boot is on again for ${group!.name}.`;
  return [own, { value: "system", ...other }];
});

// Only what it does is shown to whoever may not change that, and where nothing would come of the other.
const only = computed(() => {
  const is = !session.can("operator") || (props.why && !waits.value) ? nextOf(props.machine) : null;
  const one = choices.value.find(({ value }) => value === is);
  return one && { ...one, says: is === "own_disk" && props.why ? props.why : one.says };
});

const chosen = ref("");
watch(
  [() => props.machine, () => props.asking],
  () => {
    if (!busy.value) chosen.value = props.asking ? "system" : next.value;
  },
  { immediate: true },
);
async function choose(value: string): Promise<void> {
  chosen.value = value;
  if (value === "system" && props.machine.installs) emit("ask");
  else await ask(props.machine, value === "system" ? "start" : "own_disk");
}
</script>

<template>
  <BaseTile title="Next time it boots">
    <ul v-if="only" class="nb-rows nb-rows-tight">
      <BaseRow :name="only.name">
        <template #picture>
          <BasePicture v-if="only.value === 'own_disk'" icon="hdd" size="sm" />
          <SystemPicture v-else :system="machine.icon" size="sm" />
        </template>
        {{ only.says }}
      </BaseRow>
    </ul>
    <PictureChoice
      v-else
      v-slot="{ choice }"
      :model-value="chosen"
      label="Next time it boots"
      bare
      rows
      :choices="choices"
      @update:model-value="choose"
    >
      <BasePicture v-if="choice.value === 'own_disk'" icon="hdd" size="sm" />
      <SystemPicture v-else :system="machine.icon" size="sm" />
    </PictureChoice>
  </BaseTile>
</template>

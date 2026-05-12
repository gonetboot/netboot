<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from "vue";

import BaseApp from "@/components/BaseApp.vue";
import BaseTile from "@/components/BaseTile.vue";
import MachineApp from "@/components/MachineApp.vue";
import PickMark from "@/features/machines/components/PickMark.vue";
import type { Picks } from "@/features/machines/composables/usePicks";
import type { Together } from "@/features/machines/fleet";

// The machines of a group as icons, or those that are in none. One that is pressed opens under its row, in the slot, or is
// picked while somebody picks. Where there are very many machines it shows the first at first (cut), and the rest once
// somebody wants them.
const props = defineProps<{ of: Together; cut: boolean; opened: number; picks: Picks }>();
const emit = defineEmits<{ open: [id: number, icon: HTMLElement] }>();

const title = computed(() => props.of.group?.name ?? "On their own");
const note = computed(() => {
  const { group } = props.of;
  if (!group) return "";
  return group.paused ? "Network boot is off" : (group.boot_entry?.name ?? "Each decides for itself");
});

const FULL_ROWS = 24; // of eight, of six and of four
const all = ref(false);
const shown = computed(() => {
  const { machines } = props.of;
  return props.cut && !all.value && machines.length > FULL_ROWS ? machines.slice(0, FULL_ROWS - 1) : machines;
});
const hidden = computed(() => props.of.machines.length - shown.value.length);

// The button goes with that, so the keyboard goes on to the first that came in its place.
const list = useTemplateRef<HTMLElement>("list");
async function showAll(): Promise<void> {
  const first = shown.value.length;
  all.value = true;
  await nextTick();
  list.value?.querySelectorAll<HTMLElement>(":scope > .nb-app")[first]?.focus();
}

function press(id: number, event: MouseEvent): void {
  if (props.picks.on.value) props.picks.press(id, event.shiftKey);
  else emit("open", id, event.currentTarget as HTMLElement);
}
const picksAll = computed(() => !props.of.machines.every(({ id }) => props.picks.has(id)));
</script>

<template>
  <BaseTile :id="`group-${of.id}`" :title="title" :note="note">
    <template #end>
      <button
        v-if="picks.on.value"
        type="button"
        :aria-label="`${picksAll ? 'Pick all' : 'Pick none'} of ${title}`"
        @click="picks.pressAll(of.machines)"
      >
        {{ picksAll ? "Pick all" : "Pick none" }}
      </button>
      <RouterLink
        v-else-if="of.group"
        :to="{ name: 'group', params: { id: of.id } }"
        :aria-label="`Open group ${title}`"
      >
        Open group
      </RouterLink>
      <span v-else>In no group</span>
    </template>
    <div ref="list" class="nb-apps nb-apps-rows" :class="{ 'user-select-none': picks.on.value }">
      <template v-for="(machine, i) in shown" :key="machine.id">
        <MachineApp
          :machine="machine"
          button
          :class="{ active: picks.on.value ? picks.has(machine.id) : opened === machine.id }"
          :aria-pressed="picks.on.value ? picks.has(machine.id) : undefined"
          :aria-expanded="picks.on.value ? undefined : opened === machine.id"
          @click="press(machine.id, $event)"
        >
          <PickMark v-if="picks.on.value" :on="picks.has(machine.id)" />
        </MachineApp>
        <slot v-if="opened === machine.id && !picks.on.value" :machine="machine" :style="{ '--nb-i': i }" />
      </template>
      <BaseApp v-if="hidden" button name="and more" @click="showAll">
        <span class="nb-ico nb-ico-more">+{{ hidden.toLocaleString("en-US") }}</span>
      </BaseApp>
    </div>
  </BaseTile>
</template>

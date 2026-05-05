<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import BootChoice from "@/components/BootChoice.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { getEntries } from "@/features/entries/api";
import { changeMachine, type MachineInFull } from "@/features/machines/api";
import { nowBoots } from "@/features/machines/words";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";

// A machine that has nothing to boot is given something here, without going through all else that can be set.
const props = defineProps<{ machine: MachineInFull }>();
const emit = defineEmits<{ changed: [] }>();

const session = useSessionStore();
const toasts = useToastsStore();
const may = computed(() => session.can("operator"));

const entries = useLoad(getEntries);
onMounted(() => may.value && entries.load());

const chosen = ref(0);
const { run, busy, error, fields } = useAction(async () => {
  const machine = await changeMachine(props.machine.id, { boot_entry_id: chosen.value });
  toasts.done(...nowBoots(machine));
});
async function use(): Promise<void> {
  if (await run()) emit("changed");
  else void entries.load(); // what was chosen may be gone
}
</script>

<template>
  <BaseTile title="It has nothing to boot yet">
    <p class="text-body-secondary">
      {{ may ? "Pick what it should install or start." : "Nobody has picked what it should install or start." }}
      Until then Netboot sends it to its own disk.
    </p>
    <form v-if="may" class="nb-form" @submit.prevent="use">
      <BootChoice
        v-model="chosen"
        label="What it boots"
        bare
        :none="{ name: 'Nothing yet' }"
        :entries="entries"
        :wrong="fields.boot_entry_id || error"
      />
      <div>
        <button type="submit" class="btn btn-primary" :disabled="!chosen || busy">Use it</button>
      </div>
    </form>
  </BaseTile>
</template>

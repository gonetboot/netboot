<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useRoute } from "vue-router";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import { useAction } from "@/composables/useAction";
import { useNow } from "@/composables/useNow";
import { forget, type Stranger } from "@/features/machines/api";
import { askedToBoot } from "@/features/machines/words";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";

// Machines that wanted to boot from here, and that nobody has added.
defineProps<{ strangers: Stranger[] }>();
const emit = defineEmits<{ changed: [] }>();

const route = useRoute();
const session = useSessionStore();
const may = computed(() => session.can("operator"));
const toasts = useToastsStore();
const now = useNow();

const { run, busy, error } = useAction(async (mac: string) => {
  await forget(mac);
  toasts.done(`${mac} is forgotten.`, "It is listed here again when it asks to boot again.");
});
async function drop(mac: string): Promise<void> {
  if (await run(mac))
    document.getElementById("main")?.focus({ preventScroll: true }); // its row goes, with the button
  else if (error.value) toasts.failed("That did not work.", error.value);
  emit("changed");
}
</script>

<template>
  <template v-if="strangers.length">
    <BaseTile title="Asked to boot" note="Nobody has added these yet, so they were sent to their own disks">
      <template v-if="may && strangers.length > 1" #end>
        <RouterLink :to="{ query: { ...route.query, add: 'asked' } }">
          {{ strangers.length === 2 ? "Add both…" : `Add all ${strangers.length}…` }}
        </RouterLink>
      </template>
      <ul class="nb-rows">
        <BaseRow v-for="one in strangers" :key="one.mac" :name="one.mac" under>
          <template #picture><BasePicture icon="plus-lg" none /></template>
          {{ askedToBoot(one, now) }}
          <template v-if="may" #end>
            <button type="button" class="btn btn-sm btn-soft" :disabled="busy" @click="drop(one.mac)">Forget it</button>
            <RouterLink class="btn btn-sm btn-primary" :to="{ query: { ...route.query, add: one.mac } }">
              Add it…
            </RouterLink>
          </template>
        </BaseRow>
      </ul>
    </BaseTile>
    <BaseNote icon="info-circle">
      A machine that boots from the network and is not in the list ends up here by itself. You only have to give it a
      name.
    </BaseNote>
  </template>
  <BaseEmptyState v-else icon="plus-lg" title="Nobody is asking to boot">
    A machine that boots from the network and is not in the list ends up here by itself. You only have to give it a
    name.
  </BaseEmptyState>
</template>

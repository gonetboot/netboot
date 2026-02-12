<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import { useAction } from "@/composables/useAction";
import { useNow } from "@/composables/useNow";
import { putBack, type Holder, type NetworkInFull } from "@/features/networks/api";
import HolderRow from "@/features/networks/components/HolderRow.vue";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";

// The addresses that are in use, the lowest first, with who has each. Of many the first few are shown, and the last, where
// those are that were given out.
const props = defineProps<{ network: NetworkInFull }>();
const emit = defineEmits<{ changed: [] }>();

const session = useSessionStore();
const toasts = useToastsStore();
const now = useNow();
const may = computed(() => session.can("operator"));

const FIRST = 5;
const LAST = 3;
const all = computed(() => props.network.addresses);
const many = computed(() => all.value.length > FIRST + LAST);
const whole = ref(false);
const shown = computed(() =>
  many.value && !whole.value ? [...all.value.slice(0, FIRST), ...all.value.slice(-LAST)] : all.value,
);
const anybody = computed(() => all.value.some((one) => one.kind !== "gateway" && one.kind !== "server"));

const { run, error } = useAction(async (one: Holder) => {
  await putBack(props.network.id, one.lease_id!);
  toasts.done(`${one.address} can be given out again.`);
});
async function free(one: Holder): Promise<void> {
  if (await run(one))
    document.getElementById("main")?.focus({ preventScroll: true }); // its row goes, with the button
  else if (error.value) toasts.failed("It is not freed.", error.value);
  emit("changed");
}
</script>

<template>
  <BaseTile title="Who has which" :note="anybody ? `${all.length.toLocaleString('en-US')} in use` : ''">
    <template v-if="anybody">
      <ul class="nb-rows nb-rows-tight">
        <HolderRow v-for="one in shown" :key="one.address" :holder="one" :now="now" :may="may" @free="free(one)" />
      </ul>
      <div v-if="many" class="nb-acts">
        <button type="button" class="btn btn-sm btn-soft" :aria-expanded="whole" @click="whole = !whole">
          {{ whole ? "Show fewer" : `Show all ${all.length.toLocaleString("en-US")}` }}
        </button>
      </div>
    </template>
    <p v-else class="text-body-secondary">
      Nobody has an address here.
      <template v-if="may">
        Give one to a machine on its own page{{ network.range_from ? "." : ", or switch on giving them out." }}
      </template>
    </p>
  </BaseTile>
</template>

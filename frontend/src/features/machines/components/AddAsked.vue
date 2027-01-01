<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef } from "vue";

import type { BootEntry, Network } from "@/api/types";
import MachinePicture from "@/components/MachinePicture.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import { useAction } from "@/composables/useAction";
import type { Load } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { beginningOf, bootsWhat, saidAbove, wereAdded, wrongOfAll } from "@/features/machines/adding";
import { addMachines, type CardRequest, type Fleet, type Stranger } from "@/features/machines/api";
import GroupField from "@/features/machines/components/GroupField.vue";
import NewAddress from "@/features/machines/components/NewAddress.vue";
import { wrongIn } from "@/features/machines/draft";
import { nameTaken } from "@/features/machines/taken";
import { lastAsked } from "@/features/machines/words";
import { useToastsStore } from "@/stores/toasts";
import { some } from "@/utils/words";

// Adds machines that asked to boot, together, by the names that somebody gives them here.
const props = defineProps<{
  strangers: Stranger[];
  fleet: Fleet;
  networks: Load<Network[]>;
  entries: Load<BootEntry[]>;
  group: number; // that they are in until somebody says otherwise, and 0 for none
}>();
const emit = defineEmits<{ close: []; added: [] }>();

const id = useId();
const toasts = useToastsStore();
const now = useNow();

const those = ref(props.strangers.map((one) => ({ ...one, name: "" })));
const groupId = ref(props.group);
const address = ref<CardRequest>();

const n = computed(() => those.value.length);
const names = computed(() => those.value.map(({ name }) => name.trim()));
const group = computed(() => props.fleet.groups.find(({ id }) => id === groupId.value));
const entry = computed(() => props.entries.data.value?.find(({ id }) => id === group.value?.boot_entry?.id));
const begins = computed(() => beginningOf(entry.value, group.value, { n: n.value }));

const { run, busy, error, fields, clear } = useAction(async () => {
  const wanted = those.value.map(({ name, mac }) => ({
    name,
    group_id: groupId.value || null,
    interfaces: [{ mac, ...address.value }],
  }));
  const added = await addMachines(wanted);
  toasts.done(...wereAdded(added, begins.value, group.value, !!address.value?.next_free_on));
  emit("added");
});

const twice = (name: string, i: number): boolean =>
  names.value.slice(0, i).some((other) => other.toLowerCase() === name.toLowerCase());
const taken = computed(() =>
  names.value.map((name, i) =>
    name && twice(name, i) ? `${name} is in this list twice.` : nameTaken(name, props.fleet),
  ),
);
const wrong = computed(() =>
  taken.value.map((is, i) => {
    const refused = wrongIn(fields.value, `machines.${i}`);
    return is || refused.name || refused["interfaces.0.mac"];
  }),
);
const noAddress = computed(() => wrongOfAll(fields.value, "address") ?? wrongOfAll(fields.value, "next_free_on"));
const above = computed(() =>
  saidAbove(error.value, fields.value, (place) => /\.(name|mac|address|next_free_on|group_id)$/.test(place)),
);
const off = computed(() => !address.value || !names.value.every(Boolean) || taken.value.some(Boolean));

// What was refused is said by the places that they had, and those are others now.
const list = useTemplateRef<HTMLElement>("list");
async function leaveOut(i: number): Promise<void> {
  those.value.splice(i, 1);
  clear();
  await nextTick();
  list.value?.querySelectorAll("input")[Math.min(i, n.value - 1)]?.focus();
}
</script>

<template>
  <MakeWindow
    class="nb-make-md"
    :title="n === 1 ? 'Add a machine that asked' : `Add ${n} machines that asked`"
    :name="some(names.filter(Boolean)) || 'No names yet'"
    :says="entries.data.value && begins.says"
    :act="n === 1 ? 'Add machine' : n === 2 ? 'Add both' : `Add ${n} machines`"
    :off="off"
    :busy="busy"
    :error="above"
    @act="run"
    @close="emit('close')"
  >
    <template #picture>
      <div class="nb-pictures">
        <MachinePicture
          v-for="one in those.slice(0, n > 4 ? 3 : 4)"
          :key="one.mac"
          :machine="begins.picture"
          size="lg"
        />
        <span v-if="n > 4" class="nb-ico nb-ico-lg nb-ico-more">+{{ n - 3 }}</span>
      </div>
    </template>
    <div class="nb-form grid">
      <fieldset class="g-col-12">
        <legend class="form-label">{{ n === 1 ? "Its name" : "Their names" }}</legend>
        <div ref="list" class="nb-pairs nb-pairs-named">
          <div v-for="(one, i) in those" :key="one.mac" class="nb-pair">
            <input
              v-model="one.name"
              type="text"
              class="form-control"
              :class="{ 'is-invalid': wrong[i] }"
              :aria-label="`Name for ${one.mac}`"
              :aria-invalid="wrong[i] ? true : undefined"
              :aria-describedby="wrong[i] ? `${id}-${i}` : undefined"
              :autofocus="i === 0"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
            />
            <p>
              <b>{{ one.mac }}</b>{{ lastAsked(one, now) }}
            </p>
            <button
              v-if="n > 1"
              type="button"
              class="btn btn-soft btn-sm btn-round"
              :aria-label="`Not ${one.mac}`"
              @click="leaveOut(i)"
            >
              <i class="bi bi-x-lg" aria-hidden="true"></i>
            </button>
            <div v-if="wrong[i]" :id="`${id}-${i}`" class="invalid-feedback">{{ wrong[i] }}</div>
          </div>
        </div>
      </fieldset>
      <GroupField
        v-model="groupId"
        class="g-col-12 g-col-sm-6"
        :groups="fleet.groups"
        :help="bootsWhat(group)"
        :wrong="wrongOfAll(fields, 'group_id')"
      />
      <NewAddress
        v-model="address"
        class="g-col-12 g-col-sm-6"
        :count="n"
        :group="groupId"
        :machines="fleet.items"
        :networks="networks"
        :from="those.map((one) => one.address)"
        :wrong="noAddress"
      />
    </div>
  </MakeWindow>
</template>

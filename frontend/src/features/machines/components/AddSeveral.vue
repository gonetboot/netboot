<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from "vue";

import type { BootEntry, Network } from "@/api/types";
import AreaField from "@/components/AreaField.vue";
import BaseApp from "@/components/BaseApp.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import { useAction } from "@/composables/useAction";
import type { Load } from "@/composables/useLoad";
import { beginningOf, bootsWhat, saidAbove, wereAdded, wrongOfAll } from "@/features/machines/adding";
import { addMachines, type Fleet } from "@/features/machines/api";
import GroupField from "@/features/machines/components/GroupField.vue";
import { readList, refusedIn, type Line } from "@/features/machines/list";
import { useToastsStore } from "@/stores/toasts";
import { count } from "@/utils/words";

// Adds machines from a list that somebody has already. It is read while it is written, so all of them are fine before the
// server is asked for the first time.
const props = defineProps<{
  fleet: Fleet;
  networks: Load<Network[]>;
  entries: Load<BootEntry[]>;
  group: number; // that they are in until somebody says otherwise, and 0 for none
}>();
const emit = defineEmits<{ close: []; added: [] }>();

const toasts = useToastsStore();

const text = ref("");
const groupId = ref(props.group);
const group = computed(() => props.fleet.groups.find(({ id }) => id === groupId.value));
const entry = computed(() => props.entries.data.value?.find(({ id }) => id === group.value?.boot_entry?.id));
const begins = computed(() => beginningOf(entry.value, group.value, { n: n.value }));

// ---- line by line

const read = computed(() => readList(text.value, props.fleet, props.networks.data.value ?? []));
const refused = ref<Record<string, string>>({}); // by the line that it is about, until somebody changes that
const lines = computed(() =>
  read.value.map((line) => ({ ...line, wrong: line.wrong || refused.value[line.text] || "" })),
);
const n = computed(() => lines.value.length);
const wrong = computed(() => lines.value.filter((line) => line.wrong));
const AT_ONCE = 4;

const area = useTemplateRef("area");
function show({ at }: Line): void {
  const before = text.value.split("\n").slice(0, at - 1);
  const from = before.reduce((sum, line) => sum + line.length + 1, 0);
  area.value?.select(from, from + text.value.split("\n")[at - 1]!.length);
}

const { run, busy, error, fields } = useAction(async (sent: Line[]) => {
  const added = await addMachines(
    sent.map(({ name, mac, address }) => ({
      name,
      group_id: groupId.value || null,
      interfaces: [{ mac, address, fixed: !!address }], // see NewAddress
    })),
  );
  toasts.done(...wereAdded(added, begins.value, group.value, false));
  emit("added");
});
async function add(): Promise<void> {
  const sent = lines.value;
  if (!(await run(sent))) refused.value = refusedIn(sent, fields.value);
}
const above = computed(() => saidAbove(error.value, fields.value, (place) => place.startsWith("machines.")));

// ---- how they will look

const shown = computed(() => lines.value.slice(0, n.value > 4 ? 3 : 4));
const says = computed(() => {
  if (!n.value || !props.entries.data.value) return "";
  if (!group.value || begins.value.picture.state !== "ready") return begins.value.says;
  const does = `${begins.value.installs ? "installing" : "starting"} ${entry.value!.name}`;
  return n.value === 1 ? `In ${group.value.name}, ${does}.` : `All in ${group.value.name}, all ${does}.`;
});
</script>

<template>
  <MakeWindow
    class="nb-make-wide"
    title="Add several at once"
    :name="n === 1 ? lines[0]!.name : n ? count(n, 'machine') : 'No machines yet'"
    :says="says"
    :act="n === 1 ? 'Add machine' : n ? `Add ${count(n, 'machine')}` : 'Add machines'"
    :off="!n || read.some((line) => line.wrong)"
    :busy="busy"
    :error="above"
    @act="add"
    @close="emit('close')"
  >
    <template #picture>
      <BasePicture v-if="!n" icon="hdd-stack" none size="xl" />
      <div v-else class="nb-apps">
        <BaseApp v-for="line in shown" :key="line.at" :name="line.name">
          <MachinePicture :machine="begins.picture" />
        </BaseApp>
        <BaseApp v-if="n > 4" name="and more">
          <span class="nb-ico nb-ico-more">+{{ (n - 3).toLocaleString("en-US") }}</span>
        </BaseApp>
      </div>
    </template>
    <div class="nb-form grid">
      <AreaField
        ref="area"
        v-model="text"
        class="g-col-12"
        label="One machine a line: its name, its MAC, and an address if it has its own"
        help="Paste it from a spreadsheet or a packing list: commas and tabs are fine too."
        mono
        lines
        rows="6"
        autofocus
      />
      <GroupField
        v-model="groupId"
        class="g-col-12 g-col-sm-6"
        :groups="fleet.groups"
        :help="bootsWhat(group)"
        :wrong="wrongOfAll(fields, 'group_id')"
      />
      <div class="g-col-12 g-col-sm-6">
        <p class="form-label">Line by line</p>
        <BaseNote v-if="!n" icon="info-circle">Each is looked at here while you write it.</BaseNote>
        <BaseNote v-else-if="!wrong.length" tone="success" icon="check-circle-fill">
          {{ n === 1 ? "1 line, and it is fine" : `${count(n, "line")}, all of them fine` }}
        </BaseNote>
        <template v-else>
          <BaseNote tone="danger" icon="exclamation-circle-fill" role="alert" tabindex="-1">
            {{ n === 1 ? "It needs another look" : `${wrong.length} of ${n} need another look` }}
          </BaseNote>
          <ul class="nb-wrong-lines">
            <li v-for="line in wrong.slice(0, AT_ONCE)" :key="line.at">
              <button type="button" class="nb-to-line" @click="show(line)">Line {{ line.at }}</button>{{ line.wrong }}
            </li>
            <li v-if="wrong.length > AT_ONCE">and {{ wrong.length - AT_ONCE }} more</li>
          </ul>
        </template>
      </div>
    </div>
  </MakeWindow>
</template>

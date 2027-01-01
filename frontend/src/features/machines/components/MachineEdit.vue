<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, shallowRef } from "vue";

import type { AnswerFile, BootEntry, Network } from "@/api/types";
import AnswerField from "@/components/AnswerField.vue";
import AreaField from "@/components/AreaField.vue";
import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseTile from "@/components/BaseTile.vue";
import BootChoice from "@/components/BootChoice.vue";
import DiskField from "@/components/DiskField.vue";
import DraftForm from "@/components/DraftForm.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import NamesAndValues from "@/components/NamesAndValues.vue";
import PageHero from "@/components/PageHero.vue";
import SelectField from "@/components/SelectField.vue";
import { useDraft } from "@/composables/useDraft";
import type { Load } from "@/composables/useLoad";
import { changeMachine, getMachine, STAGES, type Fleet, type MachineInFull } from "@/features/machines/api";
import EditCards from "@/features/machines/components/EditCards.vue";
import ForWindows from "@/features/machines/components/ForWindows.vue";
import GroupField from "@/features/machines/components/GroupField.vue";
import { useItsFile } from "@/features/machines/composables/useItsFile";
import { draftOf, filledIn, mergeCards, requestOf, stillWrong, type MachineDraft } from "@/features/machines/draft";
import { nameTaken } from "@/features/machines/taken";
import { asTheirGroups } from "@/features/machines/words";
import { slug } from "@/utils/slug";
import { diskNames, mergeVariables, WINDOWS_NAMES } from "@/utils/values";
import { capital, inWords } from "@/utils/words";

const props = defineProps<{
  of: { machine: MachineInFull; fleet: Fleet; networks: Network[] };
  entries: Load<BootEntry[]>;
  files: Load<AnswerFile[]>;
}>();
const emit = defineEmits<{ changed: [] }>();
const machine = computed(() => props.of.machine);

const sent = shallowRef<MachineDraft>();
const form = useDraft(
  () => draftOf(machine.value),
  async (changes) => {
    sent.value = JSON.parse(JSON.stringify(draft.value)) as MachineDraft;
    const saved = await changeMachine(machine.value.id, requestOf(changes));
    emit("changed");
    return draftOf(saved);
  },
  {
    read: async () => draftOf(await getMachine(machine.value.id)),
    merge: { variables: mergeVariables, interfaces: mergeCards },
  },
);
const { draft, fields } = form;

// ---- what is wrong with it

const wrong = computed(() => (sent.value ? stillWrong(fields.value, sent.value, draft.value) : {}));
const howMany = computed(() => Object.keys(wrong.value).length);

// An interface that was added and never filled in is none.
function first(): Promise<boolean> {
  draft.value.interfaces = filledIn(draft.value.interfaces);
  return Promise.resolve(true);
}

// ---- what it boots, by its own choice or its group's, and which file answers its installer

const group = computed(() => props.of.fleet.groups.find(({ id }) => id === draft.value.group_id));
const inIt = computed(() => props.of.fleet.items.filter(({ group_id }) => group_id === group.value?.id));
const chosen = computed(() => {
  const { own_choice, boot_entry, icon } = machine.value;
  return own_choice && boot_entry ? { ...boot_entry, icon } : null;
});
const entry = computed(() => {
  const boots = draft.value.boot_entry_id || group.value?.boot_entry?.id;
  return props.entries.data.value?.find(({ id }) => id === boots);
});
const windows = computed(() => (entry.value?.method === "wimboot" ? entry.value.id : 0)); // which one, as it asks for more

const { its, none, asks } = useItsFile(() => ({
  files: props.files.data.value,
  saved: machine.value.own_template,
  file: draft.value.template_id,
  entry: entry.value,
  group: group.value,
}));

// ---- the rest

const about = computed(() => {
  const { state, last_install, installs, system } = machine.value;
  if (state === "ready" && !last_install)
    return `A new machine that ${installs ? "installs" : "starts"} ${system} at its next boot.`;
  const above = group.value ? "its group" : "its boot entry";
  return `What is set here is for this machine alone. What is empty comes from ${above}, its network or this server.`;
});
const stages = STAGES.map((value) => ({ value, name: capital(value) }));

// What it calls itself while it is told no other name, as the server works it out. A name can have its domain already.
const called = computed(() => {
  const { interfaces, hostname, name } = draft.value;
  const own = hostname.trim() || slug(name).replaceAll("_", "-");
  const on = interfaces.find(({ primary }) => primary)?.network;
  const told = machine.value.told.find((one) => one.name === "domain")?.value;
  const domain = told ?? props.of.networks.find(({ id }) => id === on)?.domain;
  return own && domain && !own.includes(".") ? `${own}.${domain}` : own;
});
</script>

<template>
  <PageHero :title="`Edit ${machine.name}`">
    <template #picture><MachinePicture :machine="machine" size="xl" /></template>
    {{ about }}
  </PageHero>
  <DraftForm :of="form" :what="machine.name" :first="first">
    <div class="grid">
      <div class="nb-stack g-col-12 g-col-lg-7">
        <BaseTile title="What it boots">
          <div class="nb-form">
            <BootChoice
              v-model="draft.boot_entry_id"
              label="What it boots"
              bare
              :none="asTheirGroups(group ? [group] : [])"
              :entries="entries"
              :saved="chosen"
              :wrong="wrong.boot_entry_id"
            >
              <template #none>
                <FolderPicture v-if="group" :machines="inIt" size="sm" />
                <BasePicture v-else icon="slash-lg" none />
              </template>
            </BootChoice>
            <AnswerField
              v-if="asks"
              v-model="draft.template_id"
              :files="files"
              :saved="machine.own_template"
              :none="none"
              :its="its"
              :entry="entry"
              :wrong="wrong.template_id"
            />
          </div>
        </BaseTile>
        <ForWindows
          v-if="windows"
          :key="windows"
          v-model="draft.variables"
          :entry="windows"
          :group="draft.group_id"
          :wrong="wrong.variables"
        />
        <BaseNote v-if="howMany" tone="danger" icon="exclamation-circle-fill" role="alert">
          {{ capital(inWords(howMany)) }} {{ howMany === 1 ? "thing needs" : "things need" }} another look before this
          can be saved.
        </BaseNote>
        <EditCards
          v-model="draft.interfaces"
          :machines="of.fleet.items"
          :me="machine.id"
          :group="draft.group_id"
          :networks="of.networks"
          :called="called"
          :wrong="wrong"
        />
      </div>
      <div class="nb-stack g-col-12 g-col-lg-5">
        <BaseTile title="About it">
          <div class="nb-form grid">
            <BaseField
              v-model="draft.name"
              class="g-col-12"
              label="Name"
              :wrong="nameTaken(draft.name, of.fleet, machine.id) || wrong.name"
            />
            <BaseField
              v-model="draft.hostname"
              class="g-col-12"
              label="Hostname"
              :placeholder="called"
              help="Empty: its name, on its network’s domain."
              :wrong="wrong.hostname"
            />
            <GroupField
              v-model="draft.group_id"
              class="g-col-12 g-col-sm-6"
              :groups="of.fleet.groups"
              :wrong="wrong.group_id"
            />
            <SelectField
              v-model="draft.stage"
              class="g-col-12 g-col-sm-6"
              label="Stage"
              :options="stages"
              :wrong="wrong.stage"
            />
            <AreaField v-model="draft.comment" class="g-col-12" label="Comment" rows="2" :wrong="wrong.comment" />
          </div>
        </BaseTile>
        <BaseTile title="Its own settings">
          <div class="nb-form">
            <DiskField
              v-model="draft.variables"
              :above="group ? 'As its group says' : 'As its boot entry says'"
              :windows="windows > 0"
              :wrong="wrong.variables"
            />
            <BaseField
              v-model="draft.cmdline"
              label="Extra kernel options"
              mono
              placeholder="None"
              :help="group ? 'Added after its boot entry’s and its group’s.' : 'Added after its boot entry’s.'"
              :wrong="wrong.cmdline"
            />
            <NamesAndValues
              v-model="draft.variables"
              label="Variables"
              :without="[...(windows ? WINDOWS_NAMES : []), ...diskNames(windows > 0)]"
              :help="`These have the last word over its boot entry’s${group ? ' and its group’s' : ''}.`"
              :wrong="wrong.variables"
            />
          </div>
        </BaseTile>
      </div>
    </div>
    <template #picture><MachinePicture :machine="machine" /></template>
  </DraftForm>
</template>

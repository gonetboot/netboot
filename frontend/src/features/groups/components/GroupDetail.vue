<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";

import type { MachineEvent } from "@/api/types";
import AnswerField from "@/components/AnswerField.vue";
import BaseChip from "@/components/BaseChip.vue";
import BaseField from "@/components/BaseField.vue";
import BaseMenu from "@/components/BaseMenu.vue";
import BaseSwitch from "@/components/BaseSwitch.vue";
import BaseTile from "@/components/BaseTile.vue";
import BootChoice from "@/components/BootChoice.vue";
import DiskField from "@/components/DiskField.vue";
import DraftForm from "@/components/DraftForm.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import MenuItem from "@/components/MenuItem.vue";
import NamesAndValues from "@/components/NamesAndValues.vue";
import PageHero from "@/components/PageHero.vue";
import { useAction } from "@/composables/useAction";
import { useDraft } from "@/composables/useDraft";
import { useLoad, type Load } from "@/composables/useLoad";
import { getAnswerFiles, getEntries } from "@/features/entries/api";
import { changeGroup, getGroup, sendToOwnDisks, type GroupInFull } from "@/features/groups/api";
import DeleteGroup from "@/features/groups/components/DeleteGroup.vue";
import GroupFacts from "@/features/groups/components/GroupFacts.vue";
import GroupMachines from "@/features/groups/components/GroupMachines.vue";
import LatelyTile from "@/features/groups/components/LatelyTile.vue";
import { draftOf, requestOf } from "@/features/groups/draft";
import { about, asTheEntry, EACH_DECIDES } from "@/features/groups/words";
import { askingOf } from "@/features/machines/asking";
import AskToBoot from "@/features/machines/components/AskToBoot.vue";
import { useAskToBoot } from "@/features/machines/composables/useAskToBoot";
import { planOf } from "@/features/machines/plan";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";
import { answersOf } from "@/utils/answers";
import { diskNames, mergeVariables } from "@/utils/values";

const props = defineProps<{ group: GroupInFull; lately: Load<MachineEvent[]> }>();
const emit = defineEmits<{ changed: [] }>();

const router = useRouter();
const session = useSessionStore();
const toasts = useToastsStore();
const may = computed(() => session.can("operator"));

const form = useDraft(
  () => draftOf(props.group),
  async (changes) => {
    const group = await changeGroup(props.group.id, requestOf(changes));
    emit("changed");
    return draftOf(group);
  },
  { read: async () => draftOf(await getGroup(props.group.id)), merge: { variables: mergeVariables } },
);
const { draft, fields } = form;

const entries = useLoad(getEntries);
const files = useLoad(getAnswerFiles);
onMounted(() => {
  if (may.value) void Promise.all([entries.load(), files.load()]);
});
const chosen = computed(() => entries.data.value?.find(({ id }) => id === draft.value.boot_entry_id));
const windows = computed(() => chosen.value?.method === "wimboot"); // which names its disks in another way

// The answer file of those that boot what the group does. Where it boots nothing itself, it is for whoever can read it.
const file = computed(() => {
  const known = files.data.value ?? (props.group.template ? [props.group.template] : []);
  return known.find(({ id }) => id === draft.value.template_id) ?? null;
});
const its = computed(() =>
  chosen.value
    ? answersOf(chosen.value, { group: { boot_entry: chosen.value, template: file.value } })
    : file.value && { ...file.value, wrong: "" },
);

// ---- having all of them install, or start what they boot

const plan = computed(() => planOf(props.group.machines, entries.data.value));
const { does, asking } = useAskToBoot(() => plan.value);
const button = computed(() => does.value && askingOf(props.group.machines, plan.value, props.group.name).button);

function ask(): void {
  if (props.group.paused) {
    toasts.failed("Nothing would happen.", `Network boot is off for ${props.group.name}. Switch it on first.`);
    return;
  }
  void entries.load();
  asking.value = true;
}

const { run, error } = useAction(async () => {
  await sendToOwnDisks(props.group.id);
  toasts.done("They boot from their own disks.", "None of them installs until you ask again.");
  emit("changed");
});
async function toOwnDisks(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("That did not work.", error.value);
}

const deleting = ref(false);
function deleted(): void {
  form.undo(); // there is nothing left to save it to
  void router.push({ name: "groups" });
}
</script>

<template>
  <PageHero :title="group.name">
    <template #picture><FolderPicture :machines="group.machines" size="xl" /></template>
    <template v-if="group.paused" #chip>
      <BaseChip tone="warning" icon="pause-fill">Network boot is off</BaseChip>
    </template>
    {{ about(group) }}
    <template v-if="may" #acts>
      <button v-if="button" type="button" class="btn btn-tile" @click="ask">
        <span>{{ button }}</span>
      </button>
      <BaseMenu>
        <template v-if="group.machines.length">
          <MenuItem icon="hdd" @click="toOwnDisks">Send all to their own disks</MenuItem>
          <hr class="dropdown-divider" />
        </template>
        <MenuItem icon="trash3" bad @click="deleting = true">Delete…</MenuItem>
      </BaseMenu>
    </template>
  </PageHero>
  <DraftForm v-if="may" :of="form" :what="group.name">
    <div class="grid">
      <div class="nb-stack g-col-12 g-col-lg-7">
        <GroupMachines :group="group" />
        <BaseTile title="What they boot" note="A machine that names its own still has its own">
          <div class="nb-form">
            <BootChoice
              v-model="draft.boot_entry_id"
              label="What they boot"
              bare
              :none="EACH_DECIDES"
              :entries="entries"
              :saved="group.boot_entry"
              :wrong="fields.boot_entry_id"
            />
            <AnswerField
              v-if="draft.template_id || chosen?.reads !== null"
              v-model="draft.template_id"
              :files="files"
              :saved="group.template"
              :none="asTheEntry(draft.boot_entry_id > 0, chosen)"
              :its="its"
              :entry="chosen"
              :help="its && !draft.boot_entry_id ? 'For each of them whose installer reads it.' : ''"
              :wrong="fields.template_id"
            />
          </div>
        </BaseTile>
        <BaseTile title="What it adds" note="On top of the boot entry, and under the machine">
          <div class="nb-form grid">
            <div class="nb-form g-col-12 g-col-sm-6">
              <DiskField
                v-model="draft.variables"
                above="As the boot entry says"
                :windows="windows"
                help=""
                :wrong="fields.variables"
              />
            </div>
            <BaseField
              v-model="draft.cmdline"
              class="g-col-12 g-col-sm-6"
              label="Extra kernel options"
              mono
              :wrong="fields.cmdline"
            />
            <NamesAndValues
              v-model="draft.variables"
              class="g-col-12"
              label="Variables"
              :without="diskNames(windows)"
              help="What the answer file is told for all of them."
              :wrong="fields.variables"
            />
          </div>
        </BaseTile>
      </div>
      <div class="nb-stack g-col-12 g-col-lg-5">
        <BaseTile title="About it">
          <div class="nb-form">
            <BaseField v-model="draft.name" label="Name" autocapitalize="words" :wrong="fields.name" />
            <BaseField
              v-model="draft.description"
              label="Description"
              placeholder="What they have in common"
              autocapitalize="sentences"
              :wrong="fields.description"
            />
          </div>
        </BaseTile>
        <BaseTile title="Network boot" :class="{ 'nb-warn': !draft.boots }">
          <BaseSwitch
            v-model="draft.boots"
            label="They may boot from the network"
            :about="
              draft.boots
                ? 'Switch it off during maintenance, and they boot from their own disks, whatever each of them is set to.'
                : 'Until you switch it on, they boot from their own disks, whatever each of them is set to.'
            "
          />
        </BaseTile>
        <LatelyTile :of="lately" :group="group.id" />
      </div>
    </div>
    <template #picture><FolderPicture :machines="group.machines" /></template>
  </DraftForm>
  <div v-else class="grid">
    <div class="nb-stack g-col-12 g-col-lg-7">
      <GroupMachines :group="group" />
      <GroupFacts :group="group" />
    </div>
    <div class="nb-stack g-col-12 g-col-lg-5">
      <BaseTile title="Network boot" :class="{ 'nb-warn': group.paused }">
        {{
          group.paused
            ? "Until somebody switches it on, they boot from their own disks, whatever each of them is set to."
            : "They may boot from the network."
        }}
      </BaseTile>
      <LatelyTile :of="lately" :group="group.id" />
    </div>
  </div>
  <AskToBoot
    v-if="asking"
    :machines="group.machines"
    :plan="plan"
    :group="group.name"
    :unsaved="form.changed.value > 0"
    @close="asking = false"
    @asked="emit('changed')"
  >
    <template #picture><FolderPicture :machines="group.machines" /></template>
  </AskToBoot>
  <DeleteGroup v-if="deleting" :group="group" @close="deleting = false" @changed="emit('changed')" @deleted="deleted" />
</template>

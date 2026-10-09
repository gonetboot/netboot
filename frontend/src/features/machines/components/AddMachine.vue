<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRoute } from "vue-router";

import type { BootEntry, Network } from "@/api/types";
import AnswerField from "@/components/AnswerField.vue";
import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BootChoice from "@/components/BootChoice.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import { useAction } from "@/composables/useAction";
import { useLoad, type Load } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { getAnswerFiles } from "@/features/entries/api";
import { beginningOf, copyOf, nextName, saidAbove, stillToSay, wereAdded } from "@/features/machines/adding";
import {
  addMachine,
  type Added,
  type CardRequest,
  type Fleet,
  type MachineInFull,
  type Stranger,
} from "@/features/machines/api";
import GroupField from "@/features/machines/components/GroupField.vue";
import MacField from "@/features/machines/components/MacField.vue";
import NewAddress from "@/features/machines/components/NewAddress.vue";
import { useItsFile } from "@/features/machines/composables/useItsFile";
import { wrongIn } from "@/features/machines/draft";
import { macOf } from "@/features/machines/macs";
import { macTaken, nameTaken } from "@/features/machines/taken";
import { asTheirGroups, lastAsked } from "@/features/machines/words";
import { useToastsStore } from "@/stores/toasts";

// Adds a machine by its name and its MAC, or makes one like another (like). What it looks like among the others is shown
// while somebody writes.
const props = defineProps<{
  fleet: Fleet;
  networks: Load<Network[]>;
  entries: Load<BootEntry[]>;
  strangers?: Stranger[]; // that asked to boot
  mac?: string; // that it has, and which group it is in, until somebody says otherwise
  group?: number;
  like?: MachineInFull;
}>();
const emit = defineEmits<{ close: []; added: [machine: Added] }>();

const route = useRoute();
const toasts = useToastsStore();
const now = useNow();

const name = ref("");
const mac = ref(props.mac ?? "");
const groupId = ref((props.like ? props.like.group?.id : props.group) ?? 0);
const address = ref<CardRequest>();

const group = computed(() => props.fleet.groups.find(({ id }) => id === groupId.value));
const inIt = computed(() => props.fleet.items.filter(({ group_id }) => group_id === group.value?.id));
const asked = computed(() => props.strangers?.find((one) => one.mac === macOf(mac.value)));

// ---- what it boots. While there is only one thing to boot that is chosen, unless its group says something.

const all = computed(() => props.entries.data.value);
const own = ref(props.like ? (props.like.own_choice && props.like.boot_entry_id) || 0 : undefined);
const boots = computed({
  get() {
    const only = all.value?.length === 1 && !group.value?.boot_entry ? all.value[0]!.id : 0;
    return own.value ?? only;
  },
  set: (id) => (own.value = id),
});
const entry = computed(() => all.value?.find(({ id }) => id === (boots.value || group.value?.boot_entry?.id)));

const files = useLoad(getAnswerFiles);
onMounted(files.load);
const templateId = ref(props.like?.own_template?.id ?? 0);
const {
  own: ownFile,
  its,
  none,
  asks,
} = useItsFile(() => ({
  files: files.data.value,
  saved: props.like?.own_template,
  file: templateId.value,
  entry: entry.value,
  group: group.value,
}));

const begins = computed(() => beginningOf(entry.value, group.value, { own: ownFile.value }));
const says = computed(() => {
  if (props.like) return `Everything ${props.like.name} has, but its name, its MAC and its address.`;
  return all.value ? begins.value.says : "";
});

// ---- adding it

const ITS_FIELDS = ["mac", "address", "next_free_on"];
const card = props.like ? props.like.interfaces.findIndex(({ primary }) => primary) : 0; // that it boots over
const { run, busy, error, fields } = useAction(async () => {
  const its = { mac: mac.value, ...address.value };
  const machine = await addMachine({
    ...(props.like ? copyOf(props.like, its) : { interfaces: [its] }),
    name: name.value,
    group_id: groupId.value || null,
    boot_entry_id: boots.value || null,
    template_id: templateId.value || null,
  });
  const [words, more] = wereAdded([machine], begins.value, group.value, !!address.value?.next_free_on);
  toasts.done(words, (props.like && stillToSay(props.like)) || more);
  emit("added", machine);
});

const taken = computed(() => nameTaken(name.value, props.fleet));
const off = computed(
  () =>
    !name.value.trim() ||
    !!taken.value ||
    !macOf(mac.value) ||
    !!macTaken(mac.value, props.fleet.items) ||
    !address.value,
);
const wrong = computed(() => wrongIn(fields.value, `interfaces.${card}`));
const HERE = [
  "name",
  "group_id",
  "boot_entry_id",
  "template_id",
  ...ITS_FIELDS.map((field) => `interfaces.${card}.${field}`),
];
const above = computed(() => saidAbove(error.value, fields.value, (place) => HERE.includes(place)));
</script>

<template>
  <MakeWindow
    :title="like ? `Copy ${like.name}` : 'Add a machine'"
    :name="name || 'No name yet'"
    :says="says"
    :act="like ? 'Make the copy' : 'Add machine'"
    :off="off"
    :busy="busy"
    :error="above"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><MachinePicture :machine="begins.picture" size="xl" /></template>
    <div class="nb-form grid">
      <BaseField
        v-model="name"
        class="g-col-12 g-col-sm-6"
        label="Name"
        :placeholder="nextName(like?.name ?? 'web01', fleet)"
        autofocus
        :wrong="taken || fields.name"
      />
      <MacField
        v-model="mac"
        class="g-col-12 g-col-sm-6"
        :machines="fleet.items"
        placeholder="aa:bb:cc:dd:ee:ff"
        :help="asked && lastAsked(asked, now)"
        :wrong="wrong.mac"
      />
      <BaseNote v-if="all?.length === 0" class="g-col-12" tone="warning" icon="exclamation-triangle">
        There is nothing to boot yet. You can add the machine now and choose later, or get a system first.
        <template #end><RouterLink class="nb-link" :to="{ name: 'media' }">Get a system</RouterLink></template>
      </BaseNote>
      <BootChoice
        v-else
        v-model="boots"
        class="g-col-12"
        label="Boots into"
        :none="asTheirGroups(group ? [group] : [])"
        :entries="entries"
        :wrong="fields.boot_entry_id"
      >
        <template #none>
          <FolderPicture v-if="group" :machines="inIt" size="sm" />
          <BasePicture v-else icon="slash-lg" none />
        </template>
      </BootChoice>
      <AnswerField
        v-if="asks"
        v-model="templateId"
        class="g-col-12"
        :files="files"
        :saved="like?.own_template"
        :none="none"
        :its="its"
        :entry="entry"
        stay
        :wrong="fields.template_id"
      />
      <GroupField v-model="groupId" class="g-col-12 g-col-sm-6" :groups="fleet.groups" :wrong="fields.group_id" />
      <NewAddress
        v-model="address"
        class="g-col-12 g-col-sm-6"
        :count="1"
        :group="groupId"
        :machines="fleet.items"
        :networks="networks"
        :from="asked ? [asked.address] : []"
        :like="like"
        :wrong="wrong.address || wrong.next_free_on"
      />
      <p v-if="!like && !props.mac" class="form-text g-col-12">
        Have a rack of them?
        <RouterLink class="nb-link" :to="{ query: { ...route.query, add: 'several' } }" replace>
          Add several at once
        </RouterLink>
      </p>
    </div>
  </MakeWindow>
</template>

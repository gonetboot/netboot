<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, shallowRef, useId, watch } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseTile from "@/components/BaseTile.vue";
import DraftForm from "@/components/DraftForm.vue";
import NamesAndValues from "@/components/NamesAndValues.vue";
import { useDraft } from "@/composables/useDraft";
import { changeDefaults, getDefaults } from "@/features/install-defaults/api";
import AddKey from "@/features/install-defaults/components/AddKey.vue";
import WhoLogsIn from "@/features/install-defaults/components/WhoLogsIn.vue";
import {
  draftOf,
  OWN,
  requestOf,
  wrongOthers,
  type Defaults,
  type Own,
  type Password,
} from "@/features/install-defaults/draft";
import { mergeLines } from "@/utils/merge";
import { wrongWith, type Values } from "@/utils/values";

const props = defineProps<{ defaults: Values }>();
const emit = defineEmits<{ changed: [] }>();

// What is saved, as it was heard last. Of a password the draft only says when it is to be another one.
const saved = shallowRef(props.defaults);
watch(
  () => props.defaults,
  (now) => (saved.value = now),
);
async function heard(all: Promise<Values>): Promise<Defaults> {
  saved.value = await all;
  return draftOf(saved.value);
}

const form = useDraft(
  () => draftOf(props.defaults),
  async (changes, was) => {
    const now = await heard(changeDefaults(requestOf(changes, was)));
    emit("changed");
    return now;
  },
  { read: () => heard(getDefaults()), merge: { root_authorized_keys: mergeLines } },
);
const { draft, fields } = form;
const wrong = (name: Own): string => wrongWith(name, fields.value[name]);

const has = (name: Password): boolean => Boolean(draft.value[name] ?? saved.value[name]);
const nobody = computed(() => !draft.value.root_authorized_keys && !has("root_password_crypted"));
const which = computed(() => (has("windows_admin_password") ? "a Linux machine" : "a machine"));

// What this browser knows of time zones is offered while one is written, as a wrong one stops some installers.
const zones = useId();
const ZONES = [...new Set(["UTC", ...Intl.supportedValuesOf("timeZone")])];

const adding = ref(false);
function add(keys: string): void {
  draft.value.root_authorized_keys = [draft.value.root_authorized_keys, keys].filter(Boolean).join("\n");
  adding.value = false;
}
</script>

<template>
  <BaseNote v-if="nobody" tone="warning">
    With neither a key nor a root password, {{ which }} installs and nobody can log in to it. Add a key first.
  </BaseNote>
  <DraftForm :of="form" what="the install defaults">
    <div class="grid">
      <div class="nb-stack g-col-12 g-col-lg-7">
        <WhoLogsIn v-model="draft" :saved="saved" :wrong="wrong" @add="adding = true" />
        <BaseTile title="Anything else">
          <NamesAndValues
            v-model="draft.others"
            label="Variables"
            help="Whatever your answer files read."
            :without="[...OWN]"
            :wrong="wrongOthers(fields)"
          />
        </BaseTile>
      </div>
      <div class="nb-stack g-col-12 g-col-lg-5">
        <BaseTile title="Where they are">
          <div class="nb-form grid">
            <BaseField
              v-model="draft.timezone"
              class="g-col-12"
              label="Time zone"
              placeholder="UTC"
              :list="zones"
              :wrong="wrong('timezone')"
            />
            <datalist :id="zones">
              <option v-for="zone in ZONES" :key="zone" :value="zone"></option>
            </datalist>
            <BaseField
              v-model="draft.ntp_server"
              class="g-col-12"
              label="Time server"
              placeholder="What each system comes with"
              :wrong="wrong('ntp_server')"
            />
            <BaseField
              v-model="draft.locale"
              class="g-col-6 g-col-sm-7"
              label="Locale"
              placeholder="en_US.UTF-8"
              :wrong="wrong('locale')"
            />
            <BaseField
              v-model="draft.keymap"
              class="g-col-6 g-col-sm-5"
              label="Keyboard"
              placeholder="us"
              :wrong="wrong('keymap')"
            />
            <BaseField
              v-model="draft.windows_timezone"
              class="g-col-12"
              label="Windows time zone"
              placeholder="UTC"
              help="Windows has names of its own for them."
              :wrong="wrong('windows_timezone')"
            />
          </div>
        </BaseTile>
      </div>
    </div>
    <template #picture><BasePicture icon="card-checklist" colour="green" size="lg" /></template>
  </DraftForm>
  <AddKey v-if="adding" :here="draft.root_authorized_keys" @close="adding = false" @add="add" />
</template>

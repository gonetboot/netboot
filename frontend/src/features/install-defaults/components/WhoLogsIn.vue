<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useId, useTemplateRef } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import FieldLine from "@/components/FieldLine.vue";
import SecretField from "@/components/SecretField.vue";
import type { Defaults, Own } from "@/features/install-defaults/draft";
import { begins, readKeys } from "@/features/install-defaults/keys";
import type { Values } from "@/utils/values";

// Whose keys and which passwords let somebody into a machine that Netboot has installed.
const props = defineProps<{
  saved: Values;
  wrong: (name: Own) => string;
}>();
const draft = defineModel<Defaults>({ required: true });
const emit = defineEmits<{ add: [] }>();

const keys = computed(() => readKeys(draft.value.root_authorized_keys));
const adds = useTemplateRef<HTMLButtonElement>("adds");
function take(at: number): void {
  const left = keys.value.filter((_, i) => i !== at);
  draft.value.root_authorized_keys = left.map(({ line }) => line).join("\n");
  adds.value?.focus(); // The button that was pressed goes with its key.
}

// Whoever takes a key away may think that it opens nothing any more.
const line = useId();
const taken = computed(() => {
  const left = keys.value.map((one) => one.line);
  return readKeys(props.saved.root_authorized_keys ?? "").some((one) => !left.includes(one.line));
});
const wrongKeys = computed(() => props.wrong("root_authorized_keys"));
</script>

<template>
  <BaseTile title="Who can log in" note="As root on Linux, Administrator on Windows">
    <div class="nb-form grid">
      <div class="g-col-12">
        <ul v-if="keys.length" class="nb-rows nb-rows-tight">
          <BaseRow v-for="(one, at) in keys" :key="at" :name="one.name || 'A key without a name'">
            <template #picture><BasePicture icon="key" size="sm" /></template>
            <code>{{ one.kind ? `${one.kind} ${begins(one)}` : one.line }}</code>
            <template #end>
              <button
                type="button"
                class="btn btn-soft btn-sm btn-round"
                :aria-label="`Take ${one.name || 'this key'} away`"
                @click="take(at)"
              >
                <i class="bi bi-x-lg" aria-hidden="true"></i>
              </button>
            </template>
          </BaseRow>
        </ul>
        <div class="nb-acts">
          <button
            ref="adds"
            type="button"
            class="btn btn-soft btn-sm"
            :aria-describedby="wrongKeys || taken ? line : undefined"
            @click="emit('add')"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>Add a key
          </button>
        </div>
        <FieldLine
          v-if="wrongKeys || taken"
          :id="line"
          :wrong="wrongKeys"
          help="Machines that are installed from now on do not get what you took away. The ones that have it keep it."
        />
      </div>
      <SecretField
        v-model="draft.root_password_crypted"
        class="g-col-12 g-col-sm-6"
        label="Root password"
        :saved="Boolean(saved.root_password_crypted)"
        help="Only a hash of it is kept. You can paste one as well."
        :wrong="wrong('root_password_crypted')"
      />
      <SecretField
        v-model="draft.windows_admin_password"
        class="g-col-12 g-col-sm-6"
        label="Windows Administrator password"
        :saved="Boolean(saved.windows_admin_password)"
        help="Windows takes no hash. In the answer file it is hidden, but not encrypted."
        :wrong="wrong('windows_admin_password')"
      />
    </div>
  </BaseTile>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, watch, type WritableComputedRef } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseTile from "@/components/BaseTile.vue";
import EditionField from "@/components/EditionField.vue";
import { useLoad } from "@/composables/useLoad";
import { getEditions, getEntry } from "@/features/entries/api";
import { getGroup } from "@/features/groups/api";
import { withValue, wrongWith, type Values } from "@/utils/values";

// What a machine that boots Windows can be told besides. What it says nothing of, its group does, or its boot entry.
const props = defineProps<{ entry: number; group: number; wrong?: string }>();
const variables = defineModel<Values>({ required: true });

const editions = useLoad(() => getEditions(props.entry));
onMounted(editions.load);

// Its group has the last word over its boot entry.
const above = useLoad(async () => {
  const group = props.group ? getGroup(String(props.group)) : undefined;
  const [entry, its] = await Promise.all([getEntry(String(props.entry)), group]);
  return [
    { who: "its group", variables: its?.variables ?? {} },
    { who: "its boot entry", variables: entry.variables },
  ];
});
watch(() => props.group, above.load, { immediate: true });
const whoSays = (name: string): { who: string; variables: Values } | undefined =>
  above.data.value?.find(({ variables }) => variables[name]);

const edition = computed(() => {
  const by = whoSays("windows_image");
  return { name: `As ${by?.who ?? "its boot entry"} says`, chose: by?.variables.windows_image ?? "" };
});
function otherwise(name: string): string {
  const by = whoSays(name);
  if (by) return `The one ${by.who} has`;
  return above.data.value ? "None" : "";
}

const variable = (name: string): WritableComputedRef<string> =>
  computed({
    get: () => variables.value[name] ?? "",
    set: (value) => (variables.value = withValue(variables.value, name, value)),
  });
const image = variable("windows_image");
const key = variable("windows_product_key");
const password = variable("windows_admin_password");
</script>

<template>
  <BaseTile title="For Windows">
    <div class="nb-form grid">
      <EditionField
        v-model="image"
        class="g-col-12"
        :of="editions"
        :above="edition"
        :wrong="wrongWith('windows_image', wrong)"
      />
      <BaseField
        v-model="key"
        class="g-col-12 g-col-sm-6"
        label="Product key"
        mono
        :placeholder="otherwise('windows_product_key')"
        :help="image && !key && whoSays('windows_product_key') ? 'A key fits only its own edition.' : ''"
        :wrong="wrongWith('windows_product_key', wrong)"
      />
      <BaseField
        v-model="password"
        class="g-col-12 g-col-sm-6"
        label="Administrator password"
        type="password"
        autocomplete="new-password"
        :placeholder="otherwise('windows_admin_password')"
        :wrong="wrongWith('windows_admin_password', wrong)"
      />
    </div>
  </BaseTile>
</template>

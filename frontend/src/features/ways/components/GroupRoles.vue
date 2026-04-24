<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";

import BaseNote from "@/components/BaseNote.vue";
import BaseTile from "@/components/BaseTile.vue";
import FieldLine from "@/components/FieldLine.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import SelectField from "@/components/SelectField.vue";
import { RANKS, ROLES, type AnyRole, type Role } from "@/content/roles";

// Which group gets which role, and what everybody else gets. The server keeps the groups as text, one to a line: the name,
// = and the role. A row whose group is still empty is on the page only.
const props = defineProps<{
  group: string; // what a group is called here, for whoever only hears it
  placeholder: string;
  long?: boolean; // their names take a whole line each
  by: string; // what is gone by
  fresh?: boolean;
  wrong: Partial<Record<"groups" | "others", string>>;
  fixed: Partial<Record<"groups" | "others", string>>;
}>();
const groups = defineModel<string>("groups", { required: true });
const others = defineModel<AnyRole>("others", { required: true });

interface Row {
  id: number;
  group: string;
  role: Role;
}
let ids = 0;
const row = (group: string, role: Role): Row => ({ id: ids++, group, role });
const read = (text: string): Row[] =>
  text
    .split("\n")
    .filter(Boolean)
    .map((line) => row(line.slice(0, line.lastIndexOf("=")), line.slice(line.lastIndexOf("=") + 1) as Role));
const write = (some: Row[]): string =>
  some
    .filter(({ group }) => group.trim())
    .map(({ group, role }) => `${group}=${role}`)
    .join("\n");

const rows = ref<Row[]>([]);
watch(
  groups,
  (text) => {
    if (write(rows.value) !== text) rows.value = read(text);
    if (!rows.value.length && props.fresh) rows.value = [row("", "admin")];
  },
  { immediate: true },
);
const tell = (): void => void (groups.value = write(rows.value));

const tile = useTemplateRef<HTMLElement>("tile");
const more = useTemplateRef<HTMLElement>("more");
async function add(): Promise<void> {
  rows.value.push(row("", "viewer"));
  await nextTick();
  [...(tile.value?.querySelectorAll("input") ?? [])].at(-1)?.focus();
}
function takeAway(id: number): void {
  rows.value = rows.value.filter((one) => one.id !== id);
  tell();
  more.value?.focus();
}

// Of several the server says which it means.
const line = `${useId()}-line`;
const refused = ({ group }: Row): boolean => !!group && !!props.wrong.groups?.includes(`“${group.trim()}”`);

const NOBODY = "Can’t sign in";
const roles = RANKS.map((value) => ({ value, name: ROLES[value].name }));
const anyRole: { value: AnyRole; name: string }[] = [{ value: "", name: NOBODY }, ...roles];
const nobody = computed(() => !props.fresh && !others.value && !groups.value);
</script>

<template>
  <BaseTile title="Who gets what">
    <div class="nb-form grid">
      <div ref="tile" class="g-col-12">
        <div v-if="rows.length" class="nb-given" :class="{ 'nb-given-long': long }">
          <div v-for="one in rows" :key="one.id" class="nb-gives">
            <PersonPicture :role="one.role" size="sm" />
            <input
              v-model="one.group"
              type="text"
              class="form-control nb-mono"
              :class="{ 'is-invalid': refused(one) }"
              :placeholder="placeholder"
              :aria-label="group"
              :aria-invalid="refused(one) ? true : undefined"
              :aria-describedby="refused(one) ? line : undefined"
              :disabled="!!fixed.groups"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
              @input="tell"
            />
            <select
              v-model="one.role"
              class="form-select"
              aria-label="What they are"
              :disabled="!!fixed.groups"
              @change="tell"
            >
              <option v-for="{ value, name } in roles" :key="value" :value="value">{{ name }}</option>
            </select>
            <button
              type="button"
              class="btn btn-sm btn-round btn-soft"
              :aria-label="`Take ${one.group || 'this group'} away`"
              :disabled="!!fixed.groups"
              @click="takeAway(one.id)"
            >
              <i class="bi bi-x-lg" aria-hidden="true"></i>
            </button>
          </div>
        </div>
        <FieldLine v-if="wrong.groups || fixed.groups" :id="line" :wrong="wrong.groups" :fixed="fixed.groups" />
        <div v-if="!fixed.groups" class="nb-acts">
          <button ref="more" type="button" class="btn btn-sm btn-soft" @click="add">
            <i class="bi bi-plus-lg" aria-hidden="true"></i>Add a group
          </button>
        </div>
      </div>
      <SelectField
        v-model="others"
        class="g-col-12 g-col-sm-6"
        label="Everybody else"
        :options="anyRole"
        :help="others === 'admin' ? '' : `${by} Somebody in two groups gets the higher role.`"
        :wrong="wrong.others"
        :fixed="fixed.others"
      />
      <BaseNote v-if="others === 'admin'" class="g-col-12" tone="warning">
        Everybody who can sign in there could wipe any machine here.
      </BaseNote>
      <BaseNote v-else-if="nobody" class="g-col-12" tone="warning">
        No group has a role, so nobody could sign in.
      </BaseNote>
    </div>
  </BaseTile>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import type { RouteLocationRaw } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import BaseNote from "@/components/BaseNote.vue";
import CodeLines from "@/components/CodeLines.vue";
import CopyButton from "@/components/CopyButton.vue";
import RoleChip from "@/components/RoleChip.vue";
import DocsExample from "@/features/api-docs/components/DocsExample.vue";
import DocsWords from "@/features/api-docs/components/DocsWords.vue";
import type { SentBy } from "@/features/api-docs/composables/useSentBy";
import { wordsOf, type Block, type Example } from "@/features/api-docs/reference";
import { useSessionStore } from "@/stores/session";

// One thing of the reference, of whatever kind it is.
defineProps<{
  block: Block;
  server: string;
  find: (id: string) => RouteLocationRaw;
  named: (example: Example) => string;
}>();
const emit = defineEmits<{ look: [path: string] }>();
const sentBy = defineModel<SentBy>("sentBy", { required: true });

const session = useSessionStore();

const TONES: Record<string, "primary" | "success" | "warning" | "danger"> = {
  GET: "primary",
  POST: "success",
  PUT: "warning",
  PATCH: "warning",
  DELETE: "danger",
};
</script>

<template>
  <p v-if="block.kind === 'text'"><DocsWords :words="block.words" :find="find" /></p>
  <BaseNote v-else-if="block.kind === 'warning'" tone="warning">
    <DocsWords :words="block.words" :find="find" />
  </BaseNote>
  <ul v-else-if="block.kind === 'list'">
    <li v-for="(item, i) in block.items" :key="i"><DocsWords :words="item" :find="find" /></li>
  </ul>
  <ul v-else-if="block.kind === 'requests'" class="nb-rows">
    <li v-for="{ method, path, role, says } in block.all" :key="`${method} ${path}`">
      <div class="nb-row">
        <BaseChip class="nb-docs-method" :tone="TONES[method]">{{ method }}</BaseChip>
        <div class="nb-row-words">
          <b
            ><code>{{ path }}</code> <RoleChip :role="role"
          /></b>
          <DocsWords :words="says" :find="find" />
        </div>
        <div v-if="method === 'GET' && session.can(role)" class="nb-row-end">
          <button type="button" class="btn btn-sm btn-soft" @click="emit('look', path)">
            Try it <span class="visually-hidden">{{ path }}</span>
          </button>
        </div>
      </div>
    </li>
  </ul>
  <table v-else-if="block.kind === 'table'">
    <thead v-if="block.head.some(Boolean)">
      <tr>
        <th v-for="(cell, i) in block.head" :key="i" scope="col"><DocsWords :words="wordsOf(cell)" :find="find" /></th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="(row, i) in block.rows" :key="i">
        <td v-for="(cell, j) in row" :key="j" :data-head="cell.length ? block.head[j]!.replaceAll('`', '') : ''">
          <DocsWords :words="cell" :find="find" />
        </td>
      </tr>
    </tbody>
  </table>
  <DocsExample
    v-else-if="block.kind === 'example'"
    v-model="sentBy"
    :example="block.example"
    :name="named(block.example)"
    :server="server"
  />
  <div v-else>
    <div v-if="block.language !== 'json'" class="nb-sent"><CopyButton named :value="block.text" /></div>
    <CodeLines
      :text="block.text"
      :format="block.language === 'yaml' ? 'cloud-init' : block.language === 'json' ? 'ignition' : undefined"
      label="An example"
    />
  </div>
</template>

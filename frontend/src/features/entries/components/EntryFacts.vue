<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import CodeLines from "@/components/CodeLines.vue";
import { METHODS } from "@/content/methods";
import type { EntryInFull } from "@/features/entries/api";
import WhoBootsIt from "@/features/entries/components/WhoBootsIt.vue";
import { pageOf } from "@/utils/pages";
import { toRead } from "@/utils/values";

// An entry for whoever may look and not change it. Of the secrets among its variables they are only sent the names.
const props = defineProps<{ entry: EntryInFull }>();

const loads = computed(() => {
  const { kernel, initrds, shim, cmdline, files, wimboot_args, image } = props.entry;
  const all: [string, string][] = [
    ["Kernel", kernel],
    ["Initrd", initrds.join(" ")],
    ["Shim", shim],
    ["Command line", cmdline],
    ...Object.entries(files),
    ["For wimboot", wimboot_args],
    ["Image", image],
  ];
  return all.filter(([, value]) => value);
});
const told = computed(() => toRead(props.entry.variables, props.entry.hidden_variables));
</script>

<template>
  <div class="grid">
    <div class="nb-stack g-col-12 g-col-lg-7">
      <BaseTile title="What it loads" :note="METHODS[entry.method].name">
        <dl v-if="loads.length" class="nb-facts">
          <template v-for="[name, value] in loads" :key="name">
            <dt>{{ name }}</dt>
            <dd>
              <code>{{ value }}</code>
            </dd>
          </template>
        </dl>
        <CodeLines v-else-if="entry.script" :text="entry.script" label="The script" />
        <p v-else class="text-body-secondary">Nothing yet.</p>
      </BaseTile>
      <WhoBootsIt :entry="entry" />
    </div>
    <div class="nb-stack g-col-12 g-col-lg-5">
      <BaseTile title="About it">
        <dl class="nb-facts">
          <dt>Stored as</dt>
          <dd>
            <code>{{ entry.slug }}</code>
          </dd>
          <dt>Architecture</dt>
          <dd>{{ entry.arch }}</dd>
          <template v-if="entry.description">
            <dt>Description</dt>
            <dd>{{ entry.description }}</dd>
          </template>
        </dl>
      </BaseTile>
      <BaseTile title="Unattended install">
        <dl class="nb-facts">
          <dt>Answer file</dt>
          <dd v-if="entry.template">
            <RouterLink class="nb-link" :to="pageOf('template', entry.template)">
              {{ entry.template.name }}
            </RouterLink>
          </dd>
          <dd v-else>None: it stops and asks</dd>
          <template v-for="[name, value] in told" :key="name">
            <dt>
              <code>{{ name }}</code>
            </dt>
            <dd>{{ value }}</dd>
          </template>
        </dl>
      </BaseTile>
    </div>
  </div>
</template>

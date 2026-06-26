<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseTile from "@/components/BaseTile.vue";
import type { MachineInFull, Told } from "@/features/machines/api";
import { WHO } from "@/features/machines/words";
import { useSessionStore } from "@/stores/session";
import { diskNames, DISKS } from "@/utils/values";
import { capital } from "@/utils/words";

// How a machine is set, with who says so where that is somebody else.
const props = defineProps<{ machine: MachineInFull }>();

const session = useSessionStore();

// Where both are told, the disk that is named is meant. It is not told where somebody nearer says to look for one.
const disk = computed(() => {
  const windows = props.machine.boot_entry?.method === "wimboot";
  const [named, kind] = diskNames(windows).map((name) => props.machine.told.find((one) => one.name === name));
  if (named?.value) return { is: windows ? `Disk ${named.value}` : named.value, from: from(named) };
  const only = kind && DISKS[kind.value];
  return only ? { is: only, from: from(kind) } : { is: "Automatic", from: "" };
});
const from = (one: Told): string => (one.from === "machine" ? "" : `from ${WHO[one.from]}`);
</script>

<template>
  <BaseTile title="How it is set">
    <template v-if="session.can('operator')" #end>
      <RouterLink :to="{ name: 'machine-edit', params: { id: machine.id } }">Edit</RouterLink>
    </template>
    <dl class="nb-facts">
      <dt>Group</dt>
      <dd>
        <RouterLink v-if="machine.group" :to="{ name: 'group', params: { id: machine.group.id } }">{{
          machine.group.name
        }}</RouterLink>
        <span v-else class="text-body-secondary">None</span>
      </dd>
      <dt>Hostname</dt>
      <dd>{{ machine.fqdn || machine.hostname || machine.name }}</dd>
      <dt>Stage</dt>
      <dd>{{ capital(machine.stage) }}</dd>
      <template v-if="machine.installs">
        <dt>Disk</dt>
        <dd>
          {{ disk.is }} <small v-if="disk.from">{{ disk.from }}</small>
        </dd>
      </template>
      <template v-if="machine.group?.cmdline || machine.cmdline">
        <dt>Kernel options</dt>
        <dd>
          <template v-if="machine.group?.cmdline">
            <code>{{ machine.group.cmdline }}</code> <small>from its group</small>
          </template>
          <br v-if="machine.group?.cmdline && machine.cmdline" />
          <code v-if="machine.cmdline">{{ machine.cmdline }}</code>
        </dd>
      </template>
      <template v-if="machine.comment">
        <dt>Comment</dt>
        <dd class="nb-lines">{{ machine.comment }}</dd>
      </template>
    </dl>
  </BaseTile>
</template>

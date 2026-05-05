<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { MachineInFull } from "@/features/machines/api";
import DeedButton from "@/features/machines/components/DeedButton.vue";
import DidFinish from "@/features/machines/components/DidFinish.vue";
import { adviceOn, othersOf } from "@/features/machines/words";
import { useSessionStore } from "@/stores/session";
import { lacking, type Story } from "@/utils/machines";

// What went wrong with a machine that stopped, or that has nothing it could start, and what can be done about that.
const props = defineProps<{ machine: MachineInFull; story: Story }>();
defineEmits<{ changed: [] }>();

const session = useSessionStore();
const may = computed(() => session.can("operator"));

const trouble = computed(() => {
  const { state, system, lacks, reason, group, install } = props.machine;
  if (state === "cannot_boot")
    return {
      title: "There is nothing it could start",
      said:
        `It boots into ${system}, and that entry ${lacking(lacks)}. ` +
        `Give the entry ${lacks.length > 1 ? "those" : "one"}, or choose something else for this machine.`,
      other: "Choose something else",
    };

  const { what, more } = props.story.trouble!;
  const { says, disk } = adviceOn(reason);
  // It may have been done all the same, and restarted before it had said so.
  const back = !!install?.restarted_at && may.value;
  return {
    title: `It ${what}`,
    said: [
      more,
      says,
      back && "If it did finish, say so.",
      says ? "Until then it boots from its own disk." : "Until it is installed again it boots from its own disk.",
      group?.paused && `Network boot is off for ${group.name}.`,
      othersOf(group),
    ]
      .filter(Boolean)
      .join(" "),
    other: disk && "Name a disk",
    back,
  };
});
</script>

<template>
  <section class="card nb-need">
    <div class="card-body">
      <h2>{{ trouble.title }}</h2>
      <p>{{ trouble.said }}</p>
      <div v-if="may && (story.deed || trouble.back || trouble.other)" class="nb-acts">
        <DeedButton
          v-if="story.deed"
          class="btn-sm"
          :machine="machine"
          :deed="story.deed"
          @changed="$emit('changed')"
        />
        <DidFinish v-if="trouble.back" class="btn-soft" :machine="machine" @changed="$emit('changed')" />
        <RouterLink
          v-if="trouble.other"
          class="btn btn-sm btn-soft"
          :to="{ name: 'machine-edit', params: { id: machine.id } }"
          >{{ trouble.other }}</RouterLink
        >
      </div>
    </div>
  </section>
</template>

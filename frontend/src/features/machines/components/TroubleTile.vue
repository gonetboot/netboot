<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import type { MachineInFull } from "@/features/machines/api";
import DeedButton from "@/features/machines/components/DeedButton.vue";
import DidFinish from "@/features/machines/components/DidFinish.vue";
import { adviceOn, offFor, othersOf } from "@/features/machines/words";
import { useSessionStore } from "@/stores/session";
import { lacking, untilAgain, type Story } from "@/utils/machines";

// What went wrong with a machine that stopped, or that has nothing it could start, and what can be done about that.
const props = defineProps<{ machine: MachineInFull; story: Story }>();
defineEmits<{ changed: [] }>();

const session = useSessionStore();
const may = computed(() => session.can("operator"));

const trouble = computed(() => {
  const { state, system, lacks, reason, group, install, template } = props.machine;
  if (state === "cannot_boot" && reason) {
    const whose = {
      machine: "",
      group: "Its group has that one for all in it.",
      boot_entry: "Its boot entry comes with it.",
    };
    const from = whose[template!.from];
    return {
      title: "Its installer can’t read its answer file",
      said: from
        ? `${reason} ${from} Choose another one there, or one for this machine alone.`
        : `${reason} Choose another one, and it installs at its next boot.`,
      other: from && "Choose one for it",
    };
  }
  if (state === "cannot_boot")
    return {
      title: "There is nothing it could start",
      said:
        `It boots into ${system}, and that entry ${lacking(lacks)}. ` +
        `Give the entry ${lacks.length > 1 ? "those" : "one"}, or choose something else for this machine.`,
      other: "Choose something else",
    };

  const { what, more } = props.story.trouble!;
  const { says, settings } = adviceOn(reason);
  // It may have been done all the same, and restarted before it had said so.
  const back = !!install?.restarted_at && may.value;
  return {
    title: `It ${what}`,
    said: [
      more,
      says,
      back && "If it did finish, say so.",
      says ? "Until then it boots from its own disk." : untilAgain(props.machine),
      offFor(group),
      othersOf(group),
    ]
      .filter(Boolean)
      .join(" "),
    other: settings,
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

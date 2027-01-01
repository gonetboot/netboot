<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, watch } from "vue";

import BaseSteps from "@/components/BaseSteps.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import type { State } from "@/content/states";
import { getMachine, type GroupOfThem, type Listed } from "@/features/machines/api";
import DeedButton from "@/features/machines/components/DeedButton.vue";
import { stepsOf } from "@/features/machines/steps";
import { neverAsked, nextOf, storyIn } from "@/features/machines/words";
import { useSessionStore } from "@/stores/session";
import { isInstalling } from "@/utils/machines";
import { pageOf } from "@/utils/pages";
import { ago } from "@/utils/time";

// What opens under a machine that is pressed: how it is doing and what there is to do about that, what it did, and how it
// is set. What the list knows is there at once, and the rest as soon as it is read.
const props = defineProps<{ machine: Listed; group: GroupOfThem | null }>();
const emit = defineEmits<{ close: []; changed: [] }>();

const session = useSessionStore();
const now = useNow();
const story = computed(() => storyIn(props.machine, props.group, now.value));

const whole = useLoad(() => getMachine(props.machine.id));
onMounted(whole.load);
watch(() => props.machine, whole.load);

const INSTALLS: State[] = ["booting", "installing", "silent", "stopped", "installed"];
const did = computed(() => {
  const machine = whole.data.value;
  if (!machine) return null;
  if (INSTALLS.includes(props.machine.state)) return { steps: stepsOf(machine, now.value) };
  const last = machine.last_boot_at;
  const booted = last
    ? `It last booted from here ${ago(new Date(last), now.value, true)}.`
    : "It has not booted from here yet.";
  return { says: neverAsked(machine, now.value) || booted };
});

const NEXT: Partial<Record<State, string>> = {
  booting: "Its own disk, once done",
  installing: "Its own disk, once done",
  cannot_boot: "Nothing it can start",
};
const next = computed(() => {
  const { state, installs } = props.machine;
  const system = state === "ready" || (whole.data.value && nextOf(whole.data.value) === "system");
  if (system) return installs ? "Installs" : "Starts it once";
  return NEXT[state] ?? "Its own disk";
});

// A window over the page has Escape for itself.
function closes(event: KeyboardEvent): void {
  if (event.key === "Escape" && !document.querySelector("dialog[open]")) emit("close");
}
onMounted(() => window.addEventListener("keydown", closes));
onBeforeUnmount(() => window.removeEventListener("keydown", closes));
</script>

<template>
  <section class="nb-open" :aria-label="machine.name">
    <div class="nb-open-who">
      <MachinePicture :machine="machine" size="lg" />
      <div>
        <h3>{{ machine.name }}</h3>
        <p class="text-body-secondary">{{ story.line }}</p>
      </div>
      <p>{{ story.said }}</p>
      <div class="nb-acts">
        <DeedButton
          v-if="story.deed && session.can('operator')"
          :machine="machine"
          :deed="story.deed"
          :second="isInstalling(machine)"
          @changed="emit('changed')"
        />
        <RouterLink class="btn btn-tile" :to="pageOf('machine', machine)"
          ><span>Open {{ machine.name }}</span></RouterLink
        >
      </div>
    </div>
    <div>
      <h4>What it did</h4>
      <BaseSteps v-if="did?.steps" :steps="did.steps" />
      <p v-else-if="did" class="text-body-secondary">{{ did.says }}</p>
      <p v-else class="nb-ghosts text-body-secondary" role="status">{{ whole.error.value || "Loading what it did" }}</p>
    </div>
    <div>
      <h4>How it is set</h4>
      <dl class="nb-facts">
        <dt>Boots into</dt>
        <dd :class="{ 'text-body-secondary': !machine.system }">{{ machine.system || "Nothing yet" }}</dd>
        <template v-if="machine.template">
          <dt>Answer file</dt>
          <dd>{{ machine.template.name }}</dd>
        </template>
        <dt>Address</dt>
        <dd :class="{ 'text-body-secondary': !machine.address }">{{ machine.address || "From DHCP" }}</dd>
        <dt>MAC</dt>
        <dd>{{ machine.mac }}</dd>
        <dt>Next boot</dt>
        <dd>{{ next }}</dd>
      </dl>
    </div>
  </section>
</template>

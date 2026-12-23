<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseSteps from "@/components/BaseSteps.vue";
import BaseTile from "@/components/BaseTile.vue";
import { taken } from "@/content/events";
import type { MachineInFull } from "@/features/machines/api";
import ChooseBoot from "@/features/machines/components/ChooseBoot.vue";
import DeedButton from "@/features/machines/components/DeedButton.vue";
import DidFinish from "@/features/machines/components/DidFinish.vue";
import TroubleTile from "@/features/machines/components/TroubleTile.vue";
import { stepsOf } from "@/features/machines/steps";
import { howLong, inShort, storyIn, usualOf } from "@/features/machines/words";
import { useSessionStore } from "@/stores/session";
import { isInstalling } from "@/utils/machines";
import { began, onDay } from "@/utils/time";

// What there is to say first of a machine: the install that goes on, how the last one went, or what it needs somebody for.
// It is not there for one that boots from its own disk, or waits for its next boot.
const props = defineProps<{ machine: MachineInFull; now: Date }>();
defineEmits<{ changed: [] }>();

const session = useSessionStore();
const may = computed(() => session.can("operator"));
const story = computed(() => storyIn(props.machine, props.machine.group, props.now));
const steps = computed(() => stepsOf(props.machine, props.now));
const long = computed(() => howLong(props.machine, props.now));
const usual = computed(() => usualOf(props.machine));

// When its last install was, and how long that took. Nobody knows that of one that somebody says has finished.
const lasted = computed(() => {
  const { started_at, ended_at, outcome } = props.machine.install!;
  const from = new Date(started_at);
  const day = onDay(from, props.now, true);
  if (!ended_at) return day;
  const took = taken((new Date(ended_at).getTime() - from.getTime()) / 1000);
  return outcome === "finished" ? `${day}, in ${took}` : `${day}, ${took}`;
});
</script>

<template>
  <BaseTile
    v-if="isInstalling(machine)"
    class="nb-now"
    :title="machine.state === 'booting' ? 'Just booted' : 'Installing now'"
    :note="`Began ${began(new Date(machine.at!), now)}`"
  >
    <div class="nb-two">
      <div>
        <p class="nb-big">
          {{ long.minutes }} <small>{{ long.word }}</small>
        </p>
        <p v-if="long.more" class="text-body-secondary">{{ long.more }}</p>
        <div v-if="may && story.deed?.to" class="nb-acts">
          <RouterLink class="btn btn-sm btn-soft" :to="story.deed.to">{{ story.deed.words }}</RouterLink>
        </div>
      </div>
      <BaseSteps :steps="steps" />
    </div>
  </BaseTile>
  <BaseTile
    v-else-if="machine.state === 'silent'"
    class="nb-warn"
    :title="story.line"
    :note="usual && `It usually takes ${usual}`"
  >
    <div class="nb-two">
      <div>
        <p>
          {{ inShort(machine, machine.group, now) }} {{ story.trouble?.more }}
          <template v-if="may && !machine.reason">If it did finish, say so, and it boots from its own disk.</template>
        </p>
        <div v-if="may" class="nb-acts">
          <DidFinish v-if="!machine.reason" class="btn-primary" :machine="machine" @changed="$emit('changed')" />
          <DeedButton
            v-if="story.deed"
            class="btn-sm"
            :machine="machine"
            :deed="story.deed"
            :second="!machine.reason"
            @changed="$emit('changed')"
          />
        </div>
      </div>
      <BaseSteps :steps="steps" />
    </div>
  </BaseTile>
  <ChooseBoot v-else-if="machine.state === 'nothing'" :machine="machine" @changed="$emit('changed')" />
  <template v-else-if="machine.state === 'cannot_boot' || machine.state === 'stopped'">
    <TroubleTile :machine="machine" :story="story" @changed="$emit('changed')" />
    <BaseTile v-if="machine.state === 'stopped'" title="What it did" :note="lasted"
      ><BaseSteps :steps="steps"
    /></BaseTile>
  </template>
  <BaseTile v-else title="Its last install" :note="lasted"><BaseSteps :steps="steps" /></BaseTile>
</template>

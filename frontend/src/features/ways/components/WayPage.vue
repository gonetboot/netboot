<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts" generic="W extends AnyWay">
import { computed, ref, useTemplateRef, watch } from "vue";

import BaseSwitch from "@/components/BaseSwitch.vue";
import BaseChip from "@/components/BaseChip.vue";
import DraftForm from "@/components/DraftForm.vue";
import FoldTile from "@/components/FoldTile.vue";
import PageHero from "@/components/PageHero.vue";
import type { Draft } from "@/composables/useDraft";
import { useNow } from "@/composables/useNow";
import type { AnyWay } from "@/features/ways/api";
import NotWorking from "@/features/ways/components/NotWorking.vue";
import WayChip from "@/features/ways/components/WayChip.vue";
import WayPicture from "@/features/ways/components/WayPicture.vue";
import { WAYS } from "@/features/ways/words";
import { ago } from "@/utils/time";

// The page of a way to sign in: what is set of it, beside that what can be tried and seen, and what is seldom needed
// folded away.
const props = defineProps<{
  way: W;
  form: Draft<W["settings"]>;
  seldom: (keyof W["settings"])[]; // what is folded away
  usual?: Partial<W["settings"]>; // what of that is there although nobody has said it
}>();

const on = defineModel<boolean>("on", { required: true });

const page = useTemplateRef("page");
defineExpose({ toWrong: () => page.value?.toWrong() ?? false });

const now = useNow();
const answered = computed(() => {
  const { state, asked_at } = props.way.health;
  return state === "working" && asked_at ? ` It answered ${ago(new Date(asked_at), now.value, true)}.` : "";
});

// Which variable switches it on, where one does.
const fixed = computed(() => (props.way.fixed as Partial<Record<string, string>>)[`${props.way.kind}_enabled`]);

// It is there to be seen when something in it is not as it always is, or was refused.
const open = ref(false);
const worthALook = computed(() =>
  props.seldom.some((name) => {
    const is = props.way.settings[name as keyof typeof props.way.settings];
    return (is && is !== "false" && is !== props.usual?.[name]) || props.form.fields.value[name as string];
  }),
);
watch(worthALook, (so) => (open.value ||= so), { immediate: true });
</script>

<template>
  <DraftForm ref="page" :of="form" what="how people sign in">
    <PageHero :title="WAYS[way.kind].name">
      <template #picture><WayPicture :way="way" :lit="!way.set_up" size="xl" /></template>
      <template #chip>
        <WayChip v-if="way.set_up" :health="way.health" large />
        <BaseChip v-else tone="primary">Not saved yet</BaseChip>
      </template>
      {{ WAYS[way.kind].about }}{{ answered }}
      <template v-if="way.set_up" #acts>
        <BaseSwitch v-model="on" label="On" :fixed="fixed" />
      </template>
    </PageHero>
    <NotWorking v-if="way.health.state === 'failing'" :way="way" />
    <div class="grid">
      <div class="nb-stack g-col-12 g-col-lg-7"><slot /></div>
      <div class="nb-stack g-col-12 g-col-lg-5"><slot name="side" /></div>
      <FoldTile v-model:open="open" class="g-col-12" title="Seldom needed">
        <div class="nb-form grid"><slot name="seldom" /></div>
      </FoldTile>
    </div>
    <template #picture><WayPicture :way="way" lit size="lg" /></template>
  </DraftForm>
</template>

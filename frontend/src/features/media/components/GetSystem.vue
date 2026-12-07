<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch, watchEffect } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import CardChoice from "@/components/CardChoice.vue";
import MakeWindow from "@/components/MakeWindow.vue";
import SelectField from "@/components/SelectField.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { ARCHES, type Arch } from "@/content/methods";
import IconChoice from "@/features/entries/components/IconChoice.vue";
import { addSystem, type Offer, type System } from "@/features/media/api";
import SendingImage from "@/features/media/components/SendingImage.vue";
import WhereFrom from "@/features/media/components/WhereFrom.vue";
import { useDrop } from "@/features/media/drop";
import { complete, useGetting, type Where } from "@/features/media/where";
import { aboutRelease, bring, endOf, forArch, here, offered, percentOf } from "@/features/media/words";
import { amount } from "@/utils/bytes";
import { capital } from "@/utils/words";

// Gets a system that is not here: which version, for which machines, and where from. Opened for one of the shop it is about
// that (offer). Opened to upload an image it asks first which system that is of, and most are of one without a mirror.
const props = defineProps<{ offers: Offer[]; offer?: Offer; systems: System[] }>();
const emit = defineEmits<{ close: []; changed: []; stop: [system: number] }>();

const id = ref((props.offer ?? props.offers.find(({ mirror }) => !mirror) ?? props.offers[0]!).id);
const offer = computed(() => props.offers.find((one) => one.id === id.value)!);

const draft = ref({ version: "", arch: ARCHES[0] as Arch, name: "", icon: "other" });
const where = ref<Where>({ source: props.offer?.mirror ? "mirror" : "upload", file: null, address: "", image: "" });

// ---- what there is to choose

const release = computed(() => offer.value.releases.find(({ version }) => version === draft.value.version));
const arches = computed((): Arch[] => release.value?.arches.map(({ arch }) => arch) ?? [...ARCHES]);
const build = computed(() => release.value?.arches.find(({ arch }) => arch === draft.value.arch));

const already = (version: string): System | undefined =>
  props.systems.find(
    (one) =>
      one.system === id.value &&
      one.version === version &&
      one.arch === draft.value.arch &&
      (one.state === "coming" || here(one)),
  );
const isHere = computed(() => (release.value && !sending.value ? already(release.value.version) : undefined));

const versions = computed(() =>
  offer.value.releases.map((one) => ({
    value: one.version,
    name: capital(one.version),
    says: aboutRelease(one, already(one.version)),
  })),
);
// What is past its end of life says so in a line of its own.
const helps = computed(() => {
  if (!isHere.value) return release.value && !release.value.ended ? endOf(release.value) : undefined;
  const { state, name } = isHere.value;
  return state === "coming"
    ? `${name} is on its way already.`
    : `${name} is here already. The ⋯ on its tile gets it again.`;
});
// With nothing but numbers on them they have room beside the architecture.
const beside = computed(
  () => versions.value.length > 1 && offer.value.releases.every((one) => !one.codename && !one.end_of_life),
);

// It begins with the newest version that is not here yet. One past its end of life is only taken by whoever wants that.
watch(
  id,
  () => {
    const { releases } = offer.value;
    draft.value.version =
      (releases.find(({ version, ended }) => !ended && !already(version)) ?? releases[0])?.version ?? "";
  },
  { immediate: true },
);
// Not every version is there for all machines, nor on a mirror.
watchEffect(() => {
  if (!arches.value.includes(draft.value.arch)) draft.value.arch = arches.value[0]!;
  if (where.value.source === "mirror" && !build.value?.host) where.value.source = "upload";
});

// ---- getting it

const { run, busy, error, fields, sending } = useGetting(
  where,
  (from) => addSystem({ ...draft.value, system: id.value, ...from }),
  { changed: () => emit("changed"), close: () => emit("close") },
);
const now = computed(() => props.systems.find((one) => one.id === sending.value?.id) ?? sending.value);

const { over, on: drops } = useDrop((file) => {
  if (!busy.value && !sending.value) where.value = { ...where.value, source: "upload", file };
});

// ---- what it will be

const name = computed(() =>
  forArch(release.value?.name ?? `${draft.value.name} ${draft.value.version}`.trim(), draft.value.arch),
);
const says = computed(() => {
  if (id.value === "other") return "It has no answer file of ours, so its installer asks its questions on the screen.";
  const { template } = release.value!;
  const from = where.value.source === "mirror" && build.value;
  return [
    from && `${from.bytes ? amount(from.bytes) : "It comes"} from ${from.host}.`,
    template
      ? `Its answer file, ${template.name}, is ready for it.`
      : "There is no answer file for it here, so its installer asks its questions on the screen.",
  ]
    .filter(Boolean)
    .join(" ");
});
</script>

<template>
  <MakeWindow
    class="nb-make-wide"
    :title="props.offer ? `Get ${offered(offer)}` : 'Upload an image'"
    :name="release || draft.name ? name : 'Something else'"
    :says="says"
    act="Get it"
    :off="!!isHere || !complete(where) || !!sending"
    :busy="busy"
    :error="Object.keys(fields).length ? '' : error"
    v-on="drops"
    @act="run"
    @close="emit('close')"
  >
    <template #picture>
      <SystemPicture
        :system="release ? offer.icon : draft.icon"
        size="xl"
        :percent="now ? (percentOf(now) ?? 0) : undefined"
      />
    </template>
    <fieldset class="nb-form" :disabled="busy || !!sending">
      <SelectField
        v-if="!props.offer"
        v-model="id"
        label="Which system it is of"
        :options="offers.map((one) => ({ value: one.id, name: one.label }))"
        :wrong="fields.system"
      />
      <div class="nb-form grid">
        <template v-if="id === 'other'">
          <BaseField
            v-model="draft.name"
            class="g-col-12 g-col-sm-8"
            label="What it is"
            autocapitalize="words"
            autofocus
            :wrong="fields.name"
          />
          <BaseField v-model="draft.version" class="g-col-12 g-col-sm-4" label="Version" :wrong="fields.version" />
        </template>
        <CardChoice
          v-else-if="versions.length > 1 || isHere"
          v-model="draft.version"
          class="g-col-12"
          :class="beside && 'g-col-sm-7'"
          label="Version"
          :short="beside"
          :cards="versions"
          :help="helps"
          :wrong="fields.version ?? (props.offer && fields.system)"
        />
        <BaseNote v-if="release?.ended" class="g-col-12" tone="warning" icon="hourglass-bottom">
          {{ endOf(release) }}
        </BaseNote>
        <CardChoice
          v-model="draft.arch"
          class="g-col-12"
          :class="beside && 'g-col-sm-5'"
          label="Architecture"
          :short="beside"
          :cards="arches.map((arch) => ({ value: arch, name: arch }))"
          :wrong="fields.arch"
        />
      </div>
      <WhereFrom v-if="!now" v-model="where" :mirror="build?.host" :over="over" :help="bring(offer)" :wrong="fields" />
      <IconChoice v-if="id === 'other'" v-model="draft.icon" />
    </fieldset>
    <SendingImage v-if="now" :system="now" />
    <template v-if="sending" #cancel>
      <button type="button" class="btn btn-soft" @click="emit('stop', sending.id)">Cancel</button>
    </template>
  </MakeWindow>
</template>

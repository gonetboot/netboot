<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, watch } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import CardChoice, { type Card } from "@/components/CardChoice.vue";
import PictureChoice from "@/components/PictureChoice.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { useNow } from "@/composables/useNow";
import { getImages, type Source } from "@/features/media/api";
import ImageDrop from "@/features/media/components/ImageDrop.vue";
import type { Where } from "@/features/media/where";
import { amount } from "@/utils/bytes";
import { ago } from "@/utils/time";
import { count } from "@/utils/words";

// Where a system comes from: its mirror, if it has one that this server may use, or an image from one of three places.
const props = defineProps<{
  mirror?: string; // whose that is
  over?: boolean; // somebody holds a file over the window
  help?: string; // about an image that somebody has to bring
  wrong: Readonly<Record<string, string>>;
}>();
const where = defineModel<Where>({ required: true });

const now = useNow();
const images = useLoad(getImages);
onMounted(images.load);
useKeepUp(images.load, 5, () => where.value.source === "server"); // somebody may be putting one there

const names = computed(() => (images.data.value?.items ?? []).map(({ name }) => name));
watch(names, (all) => {
  if (!all.includes(where.value.image)) where.value.image = all[0] ?? "";
});

const cards = computed((): Card<Source>[] => [
  ...(props.mirror ? [{ value: "mirror" as const, name: "Its mirror", says: props.mirror }] : []),
  { value: "upload", name: "I upload it", says: "An image on this computer" },
  { value: "address", name: "An address", says: "This server fetches it" },
  {
    value: "server",
    name: "This server",
    says: names.value.length ? `${count(names.value.length, "image is", "images are")} there` : "An image put there",
  },
]);
const choices = computed(() =>
  (images.data.value?.items ?? []).map(({ name, bytes, at }) => ({
    value: name,
    name,
    says: `${amount(bytes)}, put there ${ago(new Date(at), now.value)}`,
  })),
);
</script>

<template>
  <CardChoice v-model="where.source" label="Where it comes from" :cards="cards" :wrong="wrong.source" />
  <ImageDrop
    v-if="where.source === 'upload'"
    v-model="where.file"
    :over="over"
    :help="help"
    :wrong="wrong.bytes ?? wrong.from"
  />
  <BaseField
    v-else-if="where.source === 'address'"
    v-model="where.address"
    label="Address of the image"
    mono
    inputmode="url"
    placeholder="https://files.example.net/image.iso"
    help="This server fetches it by itself, so you can close the page."
    :wrong="wrong.from"
  />
  <template v-else-if="where.source === 'server'">
    <PictureChoice
      v-if="choices.length"
      v-model="where.image"
      label="Images on this server"
      :choices="choices"
      rows
      :wrong="wrong.from"
    >
      <BasePicture icon="disc" size="sm" />
    </PictureChoice>
    <BaseNote v-else-if="images.error.value" tone="danger">{{ images.error.value }}</BaseNote>
    <BaseNote v-else-if="images.data.value" icon="info-circle">
      There is none yet. Put one into <code>{{ images.data.value.folder }}</code> on the server, and it can be chosen
      here.
    </BaseNote>
  </template>
</template>

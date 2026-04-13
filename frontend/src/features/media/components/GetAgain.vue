<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import MakeWindow from "@/components/MakeWindow.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { getAgain, type Offer, type System } from "@/features/media/api";
import SendingImage from "@/features/media/components/SendingImage.vue";
import WhereFrom from "@/features/media/components/WhereFrom.vue";
import { useDrop } from "@/features/media/drop";
import { complete, useGetting, type Where } from "@/features/media/where";
import { bring, here, percentOf, tried } from "@/features/media/words";

// Gets a system once more, and asks where from: one that is here from an image, or one that did not get here. While it is
// here its mirror is not offered, because that has other files than an image has.
const props = defineProps<{ system: System; offer?: Offer }>();
const emit = defineEmits<{ close: []; changed: []; stop: [system: number] }>();

const last = tried(props.system);
const from = (source: string): string => (last.source === source ? last.from : "");
const where = ref<Where>({
  source: last.source === "mirror" ? "upload" : last.source,
  file: null,
  address: from("address"),
  image: from("server"),
});
const mirror = computed(() => {
  const release = props.offer?.releases.find(({ version }) => version === props.system.version);
  return here(props.system) ? "" : release?.arches.find(({ arch }) => arch === props.system.arch)?.host;
});

const { run, busy, error, fields, sending } = useGetting(
  where,
  // An address can have had a key in it, which is not shown. It is still known to the server.
  (wanted) => {
    const same = wanted.source === "address" && wanted.from === from("address");
    return getAgain(props.system.id, same ? undefined : wanted);
  },
  { changed: () => emit("changed"), close: () => emit("close") },
);

const { over, on: drops } = useDrop((file) => {
  if (!busy.value && !sending.value) where.value = { ...where.value, source: "upload", file };
});
</script>

<template>
  <MakeWindow
    :title="here(system) ? `Get ${system.name} again` : `Get ${system.name}`"
    :name="system.name"
    :says="here(system) ? 'Machines go on booting the one that is here until it is done.' : system.reason"
    act="Get it"
    :off="!complete(where) || !!sending"
    :busy="busy"
    :error="Object.keys(fields).length ? '' : error"
    v-on="drops"
    @act="run"
    @close="emit('close')"
  >
    <template #picture>
      <SystemPicture :system="system.icon" size="xl" :percent="sending ? (percentOf(system) ?? 0) : undefined" />
    </template>
    <SendingImage v-if="sending" :system="system" />
    <fieldset v-else class="nb-form" :disabled="busy">
      <WhereFrom v-model="where" :mirror="mirror" :over="over" :help="offer && bring(offer)" :wrong="fields" />
    </fieldset>
    <template v-if="sending" #cancel>
      <button type="button" class="btn btn-soft" @click="emit('stop', sending.id)">Cancel</button>
    </template>
  </MakeWindow>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";

import AreaField from "@/components/AreaField.vue";
import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import CardChoice, { type Card } from "@/components/CardChoice.vue";
import { plain } from "@/features/ways/words";

// What a SAML provider says of itself, which is at an address or pasted here. Only one of them can count, so the other one
// is empty for as long as this one is chosen. It is back as it was for whoever changes their mind.
type From = "url" | "xml";
const props = defineProps<{
  wrong: Partial<Record<From, string>>;
  fixed: Partial<Record<From, string>>;
}>();
const url = defineModel<string>("url", { required: true });
const xml = defineModel<string>("xml", { required: true });

const CARDS: Card<From>[] = [
  { value: "url", name: "At an address", says: "A new certificate reaches this server by itself" },
  { value: "xml", name: "Pasted here", says: "A new certificate means pasting it again" },
];

const from = ref<From>("url");
watch(
  [url, xml],
  () => {
    if (url.value) from.value = "url";
    else if (xml.value) from.value = "xml";
  },
  { immediate: true },
);

const texts = { url, xml };
const kept: Record<From, string> = { url: "", xml: "" }; // what each had when the other one was chosen
const chosen = computed({
  get: () => from.value,
  set: (to) => {
    kept[from.value] = texts[from.value].value;
    texts[from.value].value = "";
    texts[to].value = kept[to];
    from.value = to;
  },
});

const isFixed = computed(() => !!(props.fixed.url || props.fixed.xml));
// Without either of them the server says so of the address, and that has to be read here as well.
const says = computed(() => props.wrong.url || props.wrong.xml);
</script>

<template>
  <CardChoice v-if="!isFixed" v-model="chosen" label="Its metadata" :cards="CARDS" />
  <AreaField
    v-if="from === 'xml'"
    v-model="xml"
    label="Metadata"
    mono
    lines
    rows="7"
    placeholder="<EntityDescriptor …"
    :fixed="fixed.xml"
    :wrong="says"
  />
  <template v-else>
    <BaseField
      v-model="url"
      label="Metadata address"
      mono
      placeholder="https://idp.example.com/metadata"
      :fixed="fixed.url"
      :wrong="says"
    />
    <BaseNote v-if="plain(url)" tone="warning">
      Without https, somebody on the network could pose as your provider, and sign in as anybody.
    </BaseNote>
  </template>
</template>

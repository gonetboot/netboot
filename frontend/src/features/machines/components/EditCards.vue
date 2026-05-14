<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { nextTick, useTemplateRef } from "vue";

import type { Network } from "@/api/types";
import type { Listed } from "@/features/machines/api";
import CardFields from "@/features/machines/components/CardFields.vue";
import { takesNext, withOneMore, without, wrongIn, type CardDraft } from "@/features/machines/draft";

// The interfaces of a machine, each in a tile of its own.
defineProps<{
  machines: Listed[];
  me: number;
  group: number;
  networks: Network[];
  called: string;
  wrong: Readonly<Record<string, string>>;
}>();
const cards = defineModel<CardDraft[]>({ required: true });

const PLACES = ["Second", "Third", "Fourth", "Fifth", "Sixth", "Seventh", "Eighth", "Ninth", "Tenth"];
const titleOf = (at: number): string => {
  if (at === 0) return "Its network";
  const place = PLACES[at - 1];
  return place ? `${place} interface` : `Interface ${at + 1}`;
};

// Each of those that are given the next free address of a network gets another one.
const aheadOf = ({ network }: CardDraft, at: number): number =>
  cards.value.slice(0, at).filter((other) => takesNext(other) && other.network === network).length;

const makePrimary = (key: number): void => {
  for (const card of cards.value) card.primary = card.key === key;
};

const tiles = useTemplateRef("tiles");
const another = useTemplateRef("another");
async function add(): Promise<void> {
  cards.value = withOneMore(cards.value);
  await nextTick();
  tiles.value?.at(-1)?.focus();
}
function remove(key: number): void {
  cards.value = without(cards.value, key);
  another.value?.focus(); // what was pressed is gone
}
</script>

<template>
  <CardFields
    v-for="(card, at) in cards"
    :key="card.key"
    ref="tiles"
    :model-value="card"
    :title="titleOf(at)"
    :machines="machines"
    :me="me"
    :group="group"
    :networks="networks"
    :ahead="aheadOf(card, at)"
    :several="cards.length > 1"
    :called="called"
    :wrong="wrongIn(wrong, `interfaces.${at}`)"
    @primary="makePrimary(card.key)"
    @remove="remove(card.key)"
  />
  <div>
    <button ref="another" type="button" class="btn btn-tile" @click="add">
      <i class="bi bi-plus-lg" aria-hidden="true"></i>Add an interface
    </button>
  </div>
</template>

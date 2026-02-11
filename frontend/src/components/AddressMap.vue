<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
import type { Address, AddressKind, Machine, NetworkSettings } from "@/api/types";

// What there is to know of a network to draw it. A machine can only be told by its name where it comes along.
export interface Mapped extends Pick<NetworkSettings, "name" | "subnet" | "range_from" | "range_to"> {
  addresses: (Address & { machine?: Pick<Machine, "name"> | null })[];
}

const LOOKS: Record<AddressKind, { look: string; words: string }> = {
  gateway: { look: "own", words: "Gateway" },
  server: { look: "own", words: "This server" },
  machine: { look: "machine", words: "A machine" },
  lease: { look: "lease", words: "Given out by DHCP" },
  aside: { look: "aside", words: "Set aside" },
};
const NOT_YET: Block = { first: 0, size: 256 }; // stands for a network that is still being written
const IN_A_ROW = 32;
</script>

<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from "vue";

import { addressOf, between, blockOf, fromTo, holds, lastOf, numberOf, split, type Block } from "@/utils/addresses";

// The addresses of a network, a square each, so that what is taken and what is free is seen at once, and a key to it. More
// than 256 are drawn in blocks, bluer the more of one is in use, and one that is pressed is drawn in place of them all.
//
// It is a picture, which nobody can go through with the keyboard or have read to them. So the page it is on says who has
// which address in words as well.
const props = defineProps<{
  of: Mapped;
  me?: Pick<Machine, "id" | "name">; // whom it is shown for: that machine has a ring, and the others are counted
  size?: "sm" | "lg"; // sm is the picture of a window, without a key, and lg has the numbers of its rows
  still?: boolean; // only to be seen, as a part of something that is pressed as a whole
}>();
const emit = defineEmits<{ machine: [id: number] }>();

const network = computed(() => blockOf(props.of.subnet) ?? NOT_YET);
const givenOut = computed(() => between(props.of.range_from, props.of.range_to));
const inUse = computed(() => props.of.addresses.map((one) => ({ ...one, n: numberOf(one.address) })));
type InUse = (typeof inUse.value)[number];
const isMe = (one: InUse): boolean => one.machine_id !== null && one.machine_id === props.me?.id;

// ---- blocks, each opened in the one before it

const opened = ref<Block[]>([]);
watch(
  () => props.of.subnet,
  () => (opened.value = []),
);
const shown = computed(() => opened.value.at(-1) ?? network.value);

const picture = useTemplateRef<HTMLElement>("picture");
async function back(): Promise<void> {
  opened.value.pop();
  await nextTick();
  if (!opened.value.length) picture.value?.focus(); // the button is gone that had the keyboard
}

// ---- squares

interface Square extends Block {
  held: InUse[]; // those of it that are in use
  look: string;
}

const squares = computed(() => {
  const all = split(shown.value).map((block): Square => ({ ...block, held: [], look: "" }));
  const size = all[0]!.size;
  for (const one of inUse.value) all[Math.floor((one.n - shown.value.first) / size)]?.held.push(one);
  for (const square of all) square.look = lookOf(square);
  return all;
});
const inBlocks = computed(() => squares.value[0]!.size > 1);

function lookOf({ first, size, held }: Square): string {
  if (held[0]) return size > 1 ? "some" : LOOKS[held[0].kind].look;
  const range = givenOut.value;
  return range && first <= lastOf(range) && first + size > range.first ? "free" : "";
}

// Few of many have to be seen too, so a block is never quite as pale as one with none.
const shade = ({ size, held }: Square): number => Math.round(25 + 75 * Math.sqrt(held.length / size));

function tell({ first, size, held }: Square): string {
  if (size > 1) return `${held.length || "None"} of ${size.toLocaleString("en-US")} in use`;
  if (held[0]) return held[0].machine?.name ?? LOOKS[held[0].kind].words;
  return first === network.value.first || first === lastOf(network.value) ? "Nobody can have it" : "Free";
}

const opens = (square: Square): boolean => !props.still && (square.size > 1 || !!square.held[0]?.machine_id);
function press(square: Square): void {
  if (!opens(square)) return;
  if (square.size > 1) opened.value.push({ first: square.first, size: square.size });
  else emit("machine", square.held[0]!.machine_id!);
}

const pointedAt = ref<number>(); // by the first address of a square
function placeOf(i: number): string {
  if (i % IN_A_ROW < 6) return "nb-tell-begin";
  return i % IN_A_ROW > 25 ? "nb-tell-end" : "";
}

// A row has the number that it begins with, as far as that differs from one row to the next.
const rows = computed(() => {
  const parts = Math.ceil(Math.log2(shown.value.size) / 8);
  return squares.value
    .filter((_, i) => i % IN_A_ROW === 0)
    .map(({ first }) => `.${addressOf(first).split(".").slice(-parts).join(".")}`);
});

// ---- the key

const mine = computed(() => inUse.value.find(isMe));
const counts = computed(() => {
  const others = inUse.value.filter((one) => !isMe(one));
  const having = (kind: AddressKind): InUse[] => others.filter((one) => one.kind === kind);
  const machines = new Set(having("machine").map((one) => one.machine_id)).size;
  const leases = having("lease").length;
  const range = givenOut.value;
  const machine = props.me ? "other machine" : "machine";

  const all = [{ look: "machine", n: machines, words: machines === 1 ? machine : `${machine}s` }];
  if (leases || (range && !props.me)) all.push({ look: "lease", n: leases, words: "given out by DHCP" });
  if (props.me) return all;
  if (range) {
    const free = range.size - others.filter((one) => holds(range, one.n)).length;
    all.push({ look: "free", n: free, words: "free to give out" });
  }
  const [aside, gateway, server] = [having("aside").length, having("gateway").length, having("server").length];
  if (aside) all.push({ look: "aside", n: aside, words: "set aside" });
  const own = [gateway && "gateway", server && "this server"].filter(Boolean).join(" and ");
  if (own) all.push({ look: "own", n: gateway + server, words: own });
  return all;
});
const label = computed(() => {
  const who = counts.value.filter(({ look, n }) => look === "machine" || (look === "lease" && n));
  const said = who.map(({ n, words }) => `${n.toLocaleString("en-US")} ${words}`);
  return `The addresses of ${props.of.name}: ${[props.me?.name, ...said].filter(Boolean).join(", ")}`;
});
</script>

<template>
  <div class="nb-addresses">
    <div v-if="opened.length" class="nb-map-open">
      <button type="button" class="btn btn-sm btn-soft" @click="back">
        <i class="bi bi-chevron-left" aria-hidden="true"></i>Back
      </button>
      {{ fromTo(shown) }}
    </div>
    <div :class="{ 'nb-map-rows': size === 'lg' }">
      <div v-if="size === 'lg'" class="nb-map-numbers" aria-hidden="true">
        <span v-for="row in rows" :key="row">{{ row }}</span>
      </div>
      <div
        ref="picture"
        class="nb-map"
        :class="size && `nb-map-${size}`"
        role="img"
        :aria-label="label"
        tabindex="-1"
        @mouseleave="pointedAt = undefined"
      >
        <i
          v-for="(square, i) in squares"
          :key="square.first"
          class="nb-spot"
          :class="[
            square.look && `nb-spot-${square.look}`,
            { 'nb-spot-me': square.held.some(isMe), 'nb-spot-opens': opens(square) },
          ]"
          :style="square.look === 'some' ? { '--nb-part': shade(square) } : undefined"
          @mouseenter="pointedAt = square.first"
          @click="press(square)"
          ><span v-if="!still && pointedAt === square.first" class="nb-tell" :class="placeOf(i)"
            >{{ tell(square) }}<small>{{ square.size > 1 ? fromTo(square) : addressOf(square.first) }}</small></span
          ></i
        >
      </div>
    </div>
    <slot v-if="size !== 'sm'" name="key">
      <ul class="nb-map-key">
        <li v-if="inBlocks">
          <i v-for="part in [25, 60, 100]" :key="part" class="nb-spot nb-spot-some" :style="{ '--nb-part': part }"></i>
          <span>
            {{ squares[0]!.size.toLocaleString("en-US") }} addresses a square, bluer the more of them are in use
          </span>
        </li>
        <li v-if="me">
          <i
            v-if="mine"
            class="nb-spot nb-spot-me"
            :class="`nb-spot-${inBlocks ? 'machine' : LOOKS[mine.kind].look}`"
          ></i>
          {{ me.name }}
        </li>
        <li v-for="count in counts" :key="count.look">
          <i v-if="!inBlocks || count.look === 'free'" class="nb-spot" :class="`nb-spot-${count.look}`"></i>
          <b>{{ count.n.toLocaleString("en-US") }}</b> {{ count.words }}
        </li>
      </ul>
    </slot>
  </div>
</template>

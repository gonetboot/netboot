<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";

import BaseChip from "@/components/BaseChip.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseRow from "@/components/BaseRow.vue";
import BaseTile from "@/components/BaseTile.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useAction } from "@/composables/useAction";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { askAll, getWays, type People, type Way, type Ways } from "@/features/ways/api";
import DoorSeen from "@/features/ways/components/DoorSeen.vue";
import NotWorking from "@/features/ways/components/NotWorking.vue";
import WayChip from "@/features/ways/components/WayChip.vue";
import WayPicture from "@/features/ways/components/WayPicture.vue";
import { company, WAYS } from "@/features/ways/words";
import { useToastsStore } from "@/stores/toasts";
import { listed, some } from "@/utils/words";

const ways = useLoad(getWays);
onMounted(ways.load);

// How each does is asked while somebody looks, and is there a moment later.
useKeepUp(ways.load, 10);
useKeepUp(ways.load, 1, () => ways.data.value?.ways.some(({ health }) => health.asking) ?? false);

const failing = (of?: Ways): Way[] => of?.ways.filter(({ health }) => health.state === "failing") ?? [];
const broken = computed(() => failing(ways.data.value));

const toasts = useToastsStore();
const { run, busy, error } = useAction(async () => {
  const before = broken.value;
  const now = await askAll();
  ways.data.value = now;
  const left = failing(now);
  const them = (some: Way[]): string => listed(some.map(company));
  if (left.length) toasts.failed(`People still can’t sign in with ${them(left)}.`);
  else toasts.done(`People can sign in with ${them(before)} again.`);
});
async function again(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("That did not work.", error.value);
}

const they = ({ names, total }: People): string => some(names, total);
function says({ kind, on, people }: Ways["ways"][number]): string {
  const { has, offers } = WAYS[kind];
  if (!people.total) return on ? `${has} Nobody has used it yet.` : offers;
  if (!on) return `${has} ${they(people)} can’t sign in while it is off.`;
  return `${has} ${they(people)} ${people.total === 1 ? "uses" : "use"} it.`;
}
</script>

<template>
  <PageHeader title="Sign-in" lead="Who else can sign in here, and how." />
  <BaseLoaded v-slot="{ data }" :of="ways" what="the ways to sign in" :rows="4">
    <NotWorking v-for="way in broken" :key="way.kind" :way="way" :kept="data.kept_here.total">
      <button type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="again">Try again</button>
      <RouterLink class="btn btn-sm btn-soft" :to="{ name: 'settings-way', params: { kind: way.kind } }">
        See its settings
      </RouterLink>
    </NotWorking>
    <div class="grid">
      <div class="nb-stack g-col-12 g-col-lg-7">
        <BaseTile title="Ways to sign in">
          <ul class="nb-rows">
            <BaseRow name="Accounts kept here">
              <template #picture><BasePicture icon="key" colour="own" /></template>
              <template #chip><BaseChip tone="success">Always</BaseChip></template>
              {{ they(data.kept_here) }}. They work whatever else is on.
            </BaseRow>
            <BaseRow
              v-for="way in data.ways"
              :key="way.kind"
              :name="WAYS[way.kind].name"
              :to="{ name: 'settings-way', params: { kind: way.kind } }"
            >
              <template #picture><WayPicture :way="way" /></template>
              <template #chip><WayChip :health="way.health" /></template>
              {{ says(way) }}
            </BaseRow>
          </ul>
        </BaseTile>
        <BaseNote v-if="data.encrypted_with" icon="shield-lock">
          Passwords and keys saved here are encrypted with <code>{{ data.encrypted_with }}</code>, which is not in the
          database. Back it up as well: without it they have to be typed in again.
        </BaseNote>
      </div>
      <div class="g-col-12 g-col-lg-5">
        <BaseTile title="What people see"><DoorSeen :ways="data.ways" /></BaseTile>
      </div>
    </div>
  </BaseLoaded>
</template>

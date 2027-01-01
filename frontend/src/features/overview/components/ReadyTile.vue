<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import type { RouteLocationRaw } from "vue-router";

import BaseApp from "@/components/BaseApp.vue";
import BaseMark from "@/components/BaseMark.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseTile from "@/components/BaseTile.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { System } from "@/features/media/api";
import { howFar, percentOf } from "@/features/media/words";
import { ROOM } from "@/features/overview/layout";
import { amount } from "@/utils/bytes";
import { pageOf } from "@/utils/pages";

// The systems that machines can have from this server, and those on their way to it. One that did not get here comes first.
const props = defineProps<{ systems: System[]; may?: boolean }>();

const ORDER = ["failed", "ready", "coming"];
const TO_MEDIA = { name: "media" };

const shown = computed(() => {
  const all = props.systems.toSorted((a, b) => ORDER.indexOf(a.state) - ORDER.indexOf(b.state));
  const room = props.may ? ROOM - 1 : ROOM;
  return all.length > room ? all.slice(0, room - 1) : all;
});
const wordOf = (system: System): string =>
  ({ failed: "Stopped", ready: amount(system.bytes), coming: howFar(system) })[system.state];
const toOf = ({ state, boot_entry: entry }: System): RouteLocationRaw =>
  state === "ready" && entry ? pageOf("boot-entry", entry) : TO_MEDIA;
</script>

<template>
  <BaseTile title="Ready to install" note="Media on this server">
    <template #end><RouterLink :to="TO_MEDIA">All media</RouterLink></template>
    <div class="nb-apps nb-apps-even">
      <BaseApp
        v-for="system in shown"
        :key="system.id"
        :name="system.name"
        :word="wordOf(system)"
        :tone="system.state === 'failed' ? 'danger' : undefined"
        :to="toOf(system)"
      >
        <SystemPicture
          :system="system.icon"
          :percent="system.state === 'coming' ? (percentOf(system) ?? 0) : undefined"
        >
          <BaseMark v-if="system.state === 'failed'" icon="exclamation-lg" tone="danger" />
        </SystemPicture>
      </BaseApp>
      <BaseApp v-if="systems.length > shown.length" name="and more" :to="TO_MEDIA">
        <span class="nb-ico nb-ico-more">+{{ systems.length - shown.length }}</span>
      </BaseApp>
      <BaseApp v-if="may" name="Get another" word="From its maker" :to="TO_MEDIA">
        <BasePicture icon="plus-lg" none />
      </BaseApp>
    </div>
  </BaseTile>
</template>

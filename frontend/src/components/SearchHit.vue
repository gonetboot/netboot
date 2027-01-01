<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BasePicture from "@/components/BasePicture.vue";
import FolderPicture from "@/components/FolderPicture.vue";
import MachinePicture from "@/components/MachinePicture.vue";
import MarkedText from "@/components/MarkedText.vue";
import SheetPicture from "@/components/SheetPicture.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { Hit } from "@/utils/search";

// One thing that the search found, with the picture that it has everywhere else. What was looked for is marked where it
// was found: in its name, or else in what there is beside that.
const props = defineProps<{ hit: Hit; words: string }>();
const beside = computed(() =>
  !props.hit.name || props.hit.name.toLowerCase().includes(props.words.toLowerCase()) ? "" : props.words,
);
</script>

<template>
  <template v-if="hit.picture">
    <MachinePicture v-if="'machine' in hit.picture" :machine="hit.picture.machine" size="sm" />
    <FolderPicture v-else-if="'folder' in hit.picture" :machines="hit.picture.folder" size="xs" />
    <SystemPicture v-else-if="'system' in hit.picture" :system="hit.picture.system" size="sm" />
    <SheetPicture v-else-if="'sheet' in hit.picture" :system="hit.picture.sheet" size="sm" />
    <BasePicture v-else :icon="hit.picture.icon" :colour="hit.picture.colour" size="sm" />
  </template>
  <div class="nb-row-words">
    <b v-if="hit.name"
      ><span><MarkedText :text="hit.name" :words="words" /></span
    ></b>
    <MarkedText :text="hit.about" :words="beside" />
    <span v-if="hit.state" class="visually-hidden">, {{ hit.state }}</span>
  </div>
</template>

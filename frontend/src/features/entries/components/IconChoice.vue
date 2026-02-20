<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import PictureChoice from "@/components/PictureChoice.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import { CALLED } from "@/content/systems";

// What an entry is drawn as.
defineProps<{ bare?: boolean }>();
const icon = defineModel<string>({ required: true });

const choices = Object.entries(CALLED).map(([value, name]) => ({ value, name }));
</script>

<template>
  <PictureChoice v-slot="{ choice }" v-model="icon" label="Its icon" :bare="bare" :choices="choices" short>
    <SystemPicture :system="choice.value" />
  </PictureChoice>
</template>

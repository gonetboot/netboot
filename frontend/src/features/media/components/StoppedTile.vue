<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseMark from "@/components/BaseMark.vue";
import BaseTile from "@/components/BaseTile.vue";
import SystemPicture from "@/components/SystemPicture.vue";
import type { System } from "@/features/media/api";
import { here, kept, stopped, tried } from "@/features/media/words";

// A system that did not get here, with why, and what can be done about it. Of one that is here already, machines have what
// they had. An upload can only be tried again by somebody who has the image, and the files of a mirror cannot take the
// place of those of an image, nor the other way round.
const props = defineProps<{ system: System; may?: boolean; busy?: boolean }>();
defineEmits<{ again: []; elsewhere: []; leave: []; remove: [] }>();

const upload = computed(() => tried(props.system).source === "upload");
const elsewhere = computed(() => !upload.value && !(here(props.system) && props.system.source === "mirror"));
</script>

<template>
  <BaseTile class="nb-need">
    <div class="nb-system">
      <SystemPicture :system="system.icon" waiting><BaseMark icon="exclamation-lg" tone="danger" /></SystemPicture>
      <div class="nb-system-words">
        <h2>{{ stopped(system) }}</h2>
        {{ system.reason }}
        <template v-if="kept(system)"> What came so far is kept, so trying again goes on from there. </template>
        <template v-if="here(system)">Machines go on booting the one that is here.</template>
      </div>
      <div v-if="may" class="nb-acts">
        <button v-if="upload" type="button" class="btn btn-sm btn-primary" @click="$emit('elsewhere')">
          Upload it again…
        </button>
        <button v-else type="button" class="btn btn-sm btn-primary" :disabled="busy" @click="$emit('again')">
          Try again
        </button>
        <button v-if="elsewhere" type="button" class="btn btn-sm btn-soft" @click="$emit('elsewhere')">
          From elsewhere…
        </button>
        <button v-if="here(system)" type="button" class="btn btn-sm btn-soft" :disabled="busy" @click="$emit('leave')">
          Leave it as it is
        </button>
        <button v-else type="button" class="btn btn-sm btn-soft" :disabled="busy" @click="$emit('remove')">
          Remove
        </button>
      </div>
    </div>
  </BaseTile>
</template>

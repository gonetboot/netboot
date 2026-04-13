<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseNote from "@/components/BaseNote.vue";
import BasePicture from "@/components/BasePicture.vue";
import type { System } from "@/features/media/api";
import ComingBar from "@/features/media/components/ComingBar.vue";
import { howFar, percentOf, tried } from "@/features/media/words";
import { roughly } from "@/utils/time";

// How far this browser is with sending the image of a system.
defineProps<{ system: System }>();
</script>

<template>
  <div class="nb-soft">
    <div class="nb-system">
      <BasePicture icon="disc" size="sm" />
      <div class="nb-system-words">
        <h3>{{ tried(system).from }}</h3>
        Sent {{ howFar(system)
        }}<template v-if="system.seconds_left !== null">, {{ roughly(system.seconds_left) }} left</template>
      </div>
    </div>
    <ComingBar :name="tried(system).from" :percent="percentOf(system)" />
  </div>
  <BaseNote icon="info-circle">
    Keep this tab open until it is all there. You can close this window meanwhile, and look at other pages of Netboot.
  </BaseNote>
</template>

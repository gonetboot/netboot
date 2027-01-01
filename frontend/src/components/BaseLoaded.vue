<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts" generic="T">
import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseNote from "@/components/BaseNote.vue";
import type { Load } from "@/composables/useLoad";

// What was read from the server, once it was. Until then there is the shape of it, and if it could not be read, why not
// and a way to try again. What was there before stays while it is read again, and also when that fails, unless it is gone.
defineProps<{ of: Load<T>; what: string; rows?: number }>(); // what: as in "Loading the sessions"
</script>

<template>
  <BaseEmptyState v-if="of.gone.value" level="h1" icon="signpost-split" title="There is nothing here">
    {{ of.error.value }}
  </BaseEmptyState>
  <BaseNote v-else-if="of.error.value" tone="danger" role="alert">
    {{ of.error.value }}
    <template #end>
      <button type="button" class="btn btn-sm btn-tile" @click="of.load()">Try again</button>
    </template>
  </BaseNote>
  <slot v-if="of.data.value !== undefined && !of.gone.value" :data="of.data.value" />
  <section v-else-if="!of.error.value" class="card nb-ghosts">
    <div class="card-body">
      <p class="visually-hidden" role="status">Loading {{ what }}</p>
      <div v-for="row in rows ?? 3" :key="row" class="nb-row" aria-hidden="true">
        <span class="nb-ico nb-ghost"></span>
        <div class="nb-row-words"><i class="nb-ghost"></i><i class="nb-ghost"></i></div>
      </div>
    </div>
  </section>
</template>

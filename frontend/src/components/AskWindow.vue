<!-- SPDX-License-Identifier: Apache-2.0 -->
<script lang="ts">
export interface Change {
  icon: string;
  what: string;
  more?: string;
  bad?: boolean; // something is lost by it
}
</script>

<script setup lang="ts">
import { useId } from "vue";

import BaseDialog from "@/components/BaseDialog.vue";
import BaseNote from "@/components/BaseNote.vue";

// A window that asks before something is done that cannot be taken back, or that others will notice. It says why, and
// everything that will change. It begins at Cancel, so that Enter alone does nothing.
defineProps<{
  title: string;
  act: string; // what the button says, which is what it does
  danger?: boolean; // it deletes or wipes
  head?: string;
  will: Change[];
  busy?: boolean;
  error?: string;
}>();
const emit = defineEmits<{ close: []; act: [] }>();

const titleId = useId();
</script>

<template>
  <BaseDialog class="nb-ask" :labelledby="titleId" :stay="busy" @close="emit('close')">
    <div class="nb-ask-say">
      <slot name="picture" />
      <h2 :id="titleId">{{ title }}</h2>
      <p><slot /></p>
      <BaseNote v-if="error" tone="danger" role="alert">{{ error }}</BaseNote>
    </div>
    <div class="nb-ask-will">
      <h3>{{ head ?? "What will change" }}</h3>
      <ul class="nb-will">
        <li v-for="change in will" :key="change.what">
          <span class="nb-disc" :class="change.bad && 'nb-disc-bad'" aria-hidden="true">
            <i class="bi" :class="`bi-${change.icon}`"></i>
          </span>
          <div>
            <b>{{ change.what }}</b>{{ change.more }}
          </div>
        </li>
      </ul>
      <slot name="more" />
    </div>
    <div class="nb-ask-acts">
      <button type="button" class="btn btn-soft" autofocus :disabled="busy" @click="emit('close')">Cancel</button>
      <button
        type="button"
        class="btn"
        :class="danger ? 'btn-danger' : 'btn-primary'"
        :disabled="busy"
        @click="emit('act')"
      >
        {{ act }}
      </button>
    </div>
  </BaseDialog>
</template>

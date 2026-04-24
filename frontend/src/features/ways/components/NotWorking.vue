<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { useNow } from "@/composables/useNow";
import type { Way } from "@/features/ways/api";
import { apart, company, does, failed, SILENT } from "@/features/ways/words";
import { since } from "@/utils/time";
import { count } from "@/utils/words";

// What is said first of a way that does not work: in the list of them (kept: how many can sign in all the same), and on its
// own page, which begins with what is wrong.
const props = defineProps<{ way: Way; kept?: number }>();
const now = useNow();

const directory = computed(() => props.way.kind === "directory");
const step = computed(() => failed(props.way));
const says = computed(() => (step.value ? apart(step.value) : ["", "", ""]));
const silent = computed(() => !!step.value && does(step.value) === SILENT);
const began = computed(() => (props.way.health.since ? since(new Date(props.way.health.since), now.value) : ""));

const title = computed(() => {
  if (props.kept !== undefined || !step.value)
    return `People can’t sign in with ${directory.value ? "their directory password" : company(props.way)}`;
  return `${directory.value ? "The directory" : company(props.way)} ${does(step.value)}`;
});
</script>

<template>
  <section class="card nb-need" role="alert">
    <div class="card-body">
      <h2>{{ title }}</h2>
      <p>
        <template v-if="silent && (kept !== undefined || directory)">
          <code>{{ says[1] }}</code> has not answered since {{ began
          }}<template v-if="kept === undefined">, so nobody can sign in with a directory password</template>.
        </template>
        <template v-else-if="kept !== undefined">
          {{ says[0] }}<code v-if="says[1]">{{ says[1] }}</code
          >{{ says[2] }}. It has been like that since {{ began }}.
        </template>
        <template v-else>
          Nobody can sign in with {{ directory ? "a directory password" : "it" }} since {{ began }}.
        </template>
        {{ " " }}
        <template v-if="kept === undefined">The accounts kept here still work</template>
        <template v-else-if="kept === 1">The account kept here still works</template>
        <template v-else>The {{ count(kept, "account") }} kept here still work</template>, and whoever is signed in
        stays signed in.
      </p>
      <div v-if="$slots.default" class="nb-acts"><slot /></div>
    </div>
  </section>
</template>

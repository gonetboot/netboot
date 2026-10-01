<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, useId, useTemplateRef } from "vue";

import BaseDialog from "@/components/BaseDialog.vue";
import SigningIn from "@/components/SigningIn.vue";
import { useKeepUp } from "@/composables/useKeepUp";
import { useSessionStore } from "@/stores/session";

// For somebody whose session has ended while something on the page was not saved. The page is still there beneath this,
// out of sight, and goes on once they are signed in again: here, or in another tab.
const session = useSessionStore();
const titleId = useId();

const PROVIDERS = ["oidc", "saml"]; // they have no password here
const as = computed(() => (session.me && !PROVIDERS.includes(session.me.source) ? session.me.username : undefined));

const signing = useTemplateRef("signing");
onMounted(() => signing.value?.begin());
useKeepUp(session.lookElsewhere, 3);
</script>

<template>
  <BaseDialog class="nb-again" :labelledby="titleId" stay>
    <div class="nb-window-in">
      <header>
        <div>
          <h2 :id="titleId">Sign in to go on</h2>
          <p>You were signed out. What you have not saved is still here.</p>
        </div>
      </header>
      <div class="nb-window-body"><SigningIn ref="signing" :as="as" apart /></div>
    </div>
  </BaseDialog>
</template>

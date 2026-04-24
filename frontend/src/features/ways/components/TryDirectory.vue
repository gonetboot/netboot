<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref } from "vue";

import BaseField from "@/components/BaseField.vue";
import BaseTile from "@/components/BaseTile.vue";
import TryButton from "@/features/ways/components/TryButton.vue";
import TryResult from "@/features/ways/components/TryResult.vue";
import type { Trial } from "@/features/ways/composables/useWay";

// Tries a directory with somebody who is in it, before anybody relies on it.
const props = defineProps<{ trial: Trial }>();

const username = ref("");
const password = ref("");
const go = (): Promise<void> => props.trial.run({ username: username.value, password: password.value });
</script>

<template>
  <BaseTile title="Try it" note="With what is on this page, saved or not">
    <div class="nb-form">
      <div>
        <!-- These two are no part of what is saved, so Enter tries them. -->
        <div class="nb-form nb-form-two" @keydown.enter.prevent="go">
          <BaseField v-model="username" label="Somebody’s name" />
          <BaseField v-model="password" label="Their password" type="password" autocomplete="new-password" />
        </div>
        <p class="form-text">It is not kept. With neither, it only tries to reach the directory.</p>
      </div>
      <TryButton :trial="trial" @go="go" />
      <TryResult :trial="trial" />
    </div>
  </BaseTile>
</template>

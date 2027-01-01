<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref } from "vue";

import { APP_NAME } from "@/content/app";
import { useConnectionStore } from "@/stores/connection";
import { clock } from "@/utils/time";

// What stands over every page while the server does not answer.
const connection = useConnectionStore();
const trying = ref(false);

async function tryNow(): Promise<void> {
  trying.value = true;
  await connection.ask();
  trying.value = false;
}
</script>

<template>
  <section v-if="connection.lost" class="card nb-need" role="alert">
    <div class="card-body">
      <h2>{{ APP_NAME }} does not answer</h2>
      <p>This is how things were at {{ clock(connection.lost) }}. The page keeps trying, and goes on by itself.</p>
      <div class="nb-acts">
        <button type="button" class="btn btn-sm btn-primary" :disabled="trying" @click="tryNow">Try now</button>
      </div>
    </div>
  </section>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import BaseTile from "@/components/BaseTile.vue";

// The button of a provider, as it comes out.
defineProps<{ says: string }>();
</script>

<template>
  <BaseTile title="What people see">
    <div class="nb-seen nb-seen-one" inert aria-hidden="true">
      <span class="btn btn-soft">{{ says }}</span>
    </div>
    <p class="form-text">It stands under the username and the password.</p>
  </BaseTile>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import "bootstrap/js/dist/dropdown";

import { useTemplateRef } from "vue";

// What is seldom wanted on a page, and Delete, behind a ⋯. What is in it are MenuItems, and an <hr class="dropdown-divider">
// before what cannot be taken back.
const button = useTemplateRef<HTMLButtonElement>("button");
</script>

<template>
  <div class="dropdown">
    <button
      ref="button"
      type="button"
      class="btn btn-tile btn-round"
      data-bs-toggle="dropdown"
      aria-expanded="false"
      aria-label="More"
      title="More"
    >
      <i class="bi bi-three-dots" aria-hidden="true"></i>
    </button>
    <!-- A window gives the keyboard back to where it was. The one that opened it from here is gone by then, so it is here. -->
    <div class="dropdown-menu dropdown-menu-end" role="group" aria-label="More" @click.capture="button?.focus()">
      <slot />
    </div>
  </div>
</template>

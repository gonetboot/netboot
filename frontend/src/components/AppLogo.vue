<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The logo, drawn here and nowhere else: a network port with its pins, and over it the two lights that are on once there
// is a link. It is also a face.
defineProps<{ large?: boolean }>();
</script>

<template>
  <svg class="nb-logo" :class="{ 'nb-logo-lg': large }" viewBox="2 4 60 56" aria-hidden="true">
    <path
      class="nb-logo-lights"
      d="M2 7.6A3.6 3.6 0 0 1 5.6 4L18.4 4A3.6 3.6 0 0 1 22 7.6L22 14.4A3.6 3.6 0 0 1 18.4 18L5.6 18A3.6 3.6 0 0 1 2 14.4ZM42 7.6A3.6 3.6 0 0 1 45.6 4L58.4 4A3.6 3.6 0 0 1 62 7.6L62 14.4A3.6 3.6 0 0 1 58.4 18L45.6 18A3.6 3.6 0 0 1 42 14.4Z"
    />
    <path
      d="M2 28A4 4 0 0 1 6 24L12 24L12 33.4A1.6 1.6 0 0 0 13.6 35L14.4 35A1.6 1.6 0 0 0 16 33.4L16 24L24 24L24 33.4A1.6 1.6 0 0 0 25.6 35L26.4 35A1.6 1.6 0 0 0 28 33.4L28 24L36 24L36 33.4A1.6 1.6 0 0 0 37.6 35L38.4 35A1.6 1.6 0 0 0 40 33.4L40 24L48 24L48 33.4A1.6 1.6 0 0 0 49.6 35L50.4 35A1.6 1.6 0 0 0 52 33.4L52 24L58 24A4 4 0 0 1 62 28L62 44A4 4 0 0 1 58 48L47.2 48A1.2 1.2 0 0 0 46 49.2L46 56.4A3.6 3.6 0 0 1 42.4 60L21.6 60A3.6 3.6 0 0 1 18 56.4L18 49.2A1.2 1.2 0 0 0 16.8 48L6 48A4 4 0 0 1 2 44Z"
    />
  </svg>
</template>

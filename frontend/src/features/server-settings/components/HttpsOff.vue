<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import AskWindow, { type Change } from "@/components/AskWindow.vue";
import BasePicture from "@/components/BasePicture.vue";
import { useAction } from "@/composables/useAction";
import { changeHttps, type Https } from "@/features/server-settings/api";
import { isHere } from "@/features/server-settings/https";

const props = defineProps<{ https: Https; plain: string }>(); // plain: where these pages are without it
const emit = defineEmits<{ close: []; saved: [https: Https] }>();

const { run, busy, error } = useAction(async () => {
  emit("saved", await changeHttps({ https_enabled: "false" }));
  emit("close");
});
const will = computed((): Change[] => [
  {
    icon: "unlock",
    what: "These pages come over plain HTTP only",
    more: "Passwords that are typed into them can be read on their way.",
    bad: true,
  },
  ...(isHere(props.https)
    ? [
        {
          icon: "box-arrow-up-right",
          what: `This page goes on at ${props.plain}`,
          more: "You sign in there once more.",
        },
      ]
    : []),
  { icon: "patch-check", what: "The certificate is kept", more: "It is there when somebody turns this on again." },
]);
</script>

<template>
  <AskWindow
    title="Turn HTTPS off?"
    act="Turn it off"
    danger
    :busy="busy"
    :error="error"
    :will="will"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><BasePicture icon="unlock" colour="slate" size="lg" /></template>
    Machines notice nothing of it.
  </AskWindow>
</template>

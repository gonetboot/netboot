<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";

import AskWindow from "@/components/AskWindow.vue";
import BasePicture from "@/components/BasePicture.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import CodeLines from "@/components/CodeLines.vue";
import CopyField from "@/components/CopyField.vue";
import { useAction } from "@/composables/useAction";
import { makeMetricsToken } from "@/features/server-settings/api";

defineProps<{ another: boolean }>(); // there is one, which this one is instead of
const emit = defineEmits<{ close: []; made: [] }>();

const token = ref("");
const { run, busy, error } = useAction(async () => {
  token.value = (await makeMetricsToken()).token;
  emit("made");
});

// A piece of prometheus.yml, for the address that this page is at.
const example = computed(() =>
  [
    "- job_name: netboot",
    ...(location.protocol === "https:" ? ["  scheme: https"] : []),
    "  authorization:",
    `    credentials: ${token.value}`,
    "  static_configs:",
    `    - targets: ["${location.host}"]`,
  ].join("\n"),
);
</script>

<template>
  <AskWindow
    v-if="!token"
    :title="another ? 'Make a new token?' : 'Ask for a token?'"
    act="Make it"
    :danger="another"
    :busy="busy"
    :error="error"
    :will="[
      another
        ? { icon: 'key', what: 'The token there is stops working', more: 'At once.', bad: true }
        : { icon: 'key', what: 'It takes the token to read them', more: 'From now on, whoever asks.' },
      { icon: 'speedometer2', what: 'Prometheus reads nothing', more: 'Until you give it the new one.' },
    ]"
    @act="run"
    @close="emit('close')"
  >
    <template #picture><BasePicture icon="speedometer2" colour="slate" size="lg" /></template>
    You see it once, and give it to whatever reads the metrics.
  </AskWindow>
  <BaseWindow
    v-else
    class="nb-window-md"
    title="The metrics have a token now"
    lead="Copy it now. It is not shown again, here or anywhere."
    stay
    @close="emit('close')"
  >
    <div class="nb-form">
      <CopyField label="The token" :value="token" />
      <div>
        <p class="form-label">For Prometheus</p>
        <CodeLines :text="example" wrap label="What to write in prometheus.yml" />
      </div>
    </div>
    <template #foot>
      <button type="button" class="btn btn-primary" @click="emit('close')">I have copied it</button>
    </template>
  </BaseWindow>
</template>

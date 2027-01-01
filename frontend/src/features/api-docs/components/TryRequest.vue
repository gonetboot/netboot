<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref } from "vue";

import { call } from "@/api/http";
import BaseField from "@/components/BaseField.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseWindow from "@/components/BaseWindow.vue";
import CodeLines from "@/components/CodeLines.vue";
import CopyButton from "@/components/CopyButton.vue";
import { useLoad } from "@/composables/useLoad";

// What this server answers to a request that only reads, asked as whoever is looking at the page.
const props = defineProps<{ path: string }>();
const emit = defineEmits<{ close: [] }>();

const wanted = ref("");
const answer = useLoad(async () => JSON.stringify(await call("GET", wanted.value.trim()), null, 2));

// Something has to stand for what whoever asks would know. Of what has a number, the first one will do.
async function filled(): Promise<string> {
  const [, list, rest] = /^(\/[a-z-]+)\/:id(.*)$/.exec(props.path) ?? [];
  if (!list) return props.path.replace(":format", "preseed").replace(":name", "debian-preseed");
  const { items } = await call<{ items: { id: number }[] }>("GET", list);
  return `${list}/${items[0]?.id ?? 1}${rest}`;
}
onMounted(async () => {
  wanted.value = await filled().catch(() => props.path.replace(":id", "1"));
  await answer.load();
});
</script>

<template>
  <BaseWindow
    class="nb-window-lg"
    :title="`GET ${wanted || path}`"
    lead="What this server answers to you right now. A script gets the same."
    @close="emit('close')"
  >
    <form class="nb-try" @submit.prevent="answer.load">
      <BaseField v-model="wanted" label="What to ask for, after /api/v1" autocapitalize="none" spellcheck="false" />
      <button type="submit" class="btn btn-primary">Ask</button>
      <CopyButton named :value="answer.data.value ?? ''" />
    </form>
    <BaseNote v-if="answer.error.value" tone="danger" role="alert">{{ answer.error.value }}</BaseNote>
    <CodeLines v-else-if="answer.data.value" :text="answer.data.value" format="ignition" label="The answer" />
  </BaseWindow>
</template>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import BaseSegments, { type Segment } from "@/components/BaseSegments.vue";
import CodeLines from "@/components/CodeLines.vue";
import CopyButton from "@/components/CopyButton.vue";
import { asCurl, asTask } from "@/features/api-docs/commands";
import type { SentBy } from "@/features/api-docs/composables/useSentBy";
import type { Example } from "@/features/api-docs/reference";

// A request that can be taken over as it is: as a command, or as a task for Ansible.
const props = defineProps<{ example: Example; name: string; server: string }>();

const sentBy = defineModel<SentBy>({ required: true });
const WAYS: Segment<SentBy>[] = [
  { value: "curl", name: "curl" },
  { value: "ansible", name: "Ansible" },
];
const text = computed(() =>
  sentBy.value === "ansible" ? asTask(props.name, props.example, props.server) : asCurl(props.example, props.server),
);
</script>

<template>
  <div>
    <div class="nb-sent">
      <BaseSegments v-model="sentBy" label="How it is sent" :segments="WAYS" />
      <CopyButton named :value="text" />
    </div>
    <CodeLines :text="text" :format="sentBy === 'ansible' ? 'cloud-init' : undefined" :label="name" />
  </div>
</template>

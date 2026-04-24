<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from "vue";

import BaseEmptyState from "@/components/BaseEmptyState.vue";
import BaseLoaded from "@/components/BaseLoaded.vue";
import PageBack from "@/components/PageBack.vue";
import { useAction } from "@/composables/useAction";
import { useKeepUp } from "@/composables/useKeepUp";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { getWay, makeKey, type Kind } from "@/features/ways/api";
import DirectoryDetail from "@/features/ways/components/DirectoryDetail.vue";
import OidcDetail from "@/features/ways/components/OidcDetail.vue";
import SamlDetail from "@/features/ways/components/SamlDetail.vue";
import { WAYS } from "@/features/ways/words";
import { useToastsStore } from "@/stores/toasts";

const props = defineProps<{ kind: Kind }>();

const way = useLoad(() => getWay(props.kind));
onMounted(way.load);
usePageTitle(computed(() => WAYS[props.kind].name));

// How it does is asked while somebody looks, and is there a moment later.
useKeepUp(way.load, 10);
useKeepUp(way.load, 1, () => way.data.value?.health.asking ?? false);

// Until somebody begins, there is only what it takes.
const begun = ref(false);
const toasts = useToastsStore();
const { run, error } = useAction(async () => {
  // A SAML provider wants to know this server first, by a certificate.
  if (props.kind === "saml") {
    await makeKey(way.data.value!.address);
    await way.load();
  }
  begun.value = true;
  await nextTick();
  document.getElementById("main")?.focus({ preventScroll: true });
});
async function begin(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("That did not work.", error.value);
}
</script>

<template>
  <PageBack :to="{ name: 'settings-sign-in' }">Sign-in</PageBack>
  <BaseLoaded v-slot="{ data }" :of="way" what="the settings">
    <BaseEmptyState
      v-if="!data.set_up && !begun"
      level="h1"
      :icon="WAYS[kind].icon"
      :colour="WAYS[kind].colour"
      :title="WAYS[kind].none"
    >
      {{ WAYS[kind].takes }}
      <template #acts><button type="button" class="btn btn-primary" @click="begin">Set it up</button></template>
    </BaseEmptyState>
    <DirectoryDetail v-else-if="data.kind === 'directory'" :way="data" @changed="way.load" />
    <OidcDetail v-else-if="data.kind === 'oidc'" :way="data" @changed="way.load" />
    <SamlDetail v-else :way="data" @changed="way.load" />
  </BaseLoaded>
</template>

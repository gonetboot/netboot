<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onScopeDispose, watch, watchEffect } from "vue";
import { useRoute, useRouter } from "vue-router";

import { onUnauthorized } from "@/api/http";
import AppFrame from "@/components/AppFrame.vue";
import AppToasts from "@/components/AppToasts.vue";
import AppUnreached from "@/components/AppUnreached.vue";
import SignInAgain from "@/components/SignInAgain.vue";
import { useLostFocus } from "@/composables/useLostFocus";
import { APP_NAME } from "@/content/app";
import { signInFirst } from "@/router/guards";
import { useConnectionStore } from "@/stores/connection";
import { useSessionStore } from "@/stores/session";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const connection = useConnectionStore();
const titles = useTitleStore();

const title = computed(() => titles.own || route.meta.title || "");
watchEffect(() => {
  document.title = title.value ? `${title.value} · ${APP_NAME}` : APP_NAME;
});
useLostFocus();

// A session that ends while a page is open, here or in another tab, leads to the sign-in page and back again. From a
// page with something on it that is not saved it leads nowhere: they sign in over it (SignInAgain).
onScopeDispose(
  onUnauthorized(() => {
    if (!route.meta.door && !session.ended) void router.push(signInFirst(route));
  }),
);

// Without knowing who is there no page can be shown, so the address that the browser is at is gone to once more.
const again = (): void => void router.replace({ ...router.resolve(router.options.history.location), force: true });
watch(
  () => connection.returns,
  () => {
    if (session.trouble) again();
  },
);

// Whoever may do less than before, or more, is asked at the same door again, and so is somebody else.
watch(
  () => session.me && `${session.me.id} ${session.me.role}`,
  (now, before) => {
    if (now && before) again();
  },
);

// What somebody was told is not for whoever comes after them.
const toasts = useToastsStore();
let last: number | undefined;
watch(
  () => session.me?.id,
  (now) => {
    if (!now) return;
    if (last && now !== last) toasts.clear();
    last = now;
  },
  { immediate: true },
);
</script>

<template>
  <a class="nb-skip visually-hidden-focusable" href="#main">Skip to the page</a>
  <AppUnreached v-if="session.trouble" @retry="again" />
  <RouterView v-else-if="route.meta.door" />
  <!-- Everybody has their own: whoever comes after somebody else sees nothing of what those had open. -->
  <AppFrame v-else-if="session.me" :key="session.me.id" :class="{ invisible: session.ended }">
    <!-- A page for each address: going from one machine to another begins anew. So does whoever may do more by now, or less. -->
    <RouterView v-slot="{ Component }">
      <component :is="Component" :key="`${session.me.role} ${route.path}`" />
    </RouterView>
  </AppFrame>
  <SignInAgain v-if="session.ended" />
  <AppToasts />
</template>

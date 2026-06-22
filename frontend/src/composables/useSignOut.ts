// SPDX-License-Identifier: Apache-2.0

import type { Ref } from "vue";
import { useRouter } from "vue-router";

import { useAction } from "@/composables/useAction";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";
import { useUnsavedStore } from "@/stores/unsaved";

// useSignOut is for the buttons that end the session, and says when that did not work: whoever leaves a computer has to
// know that they are still signed in at it.
export function useSignOut(): { signOut: () => Promise<void>; leaving: Readonly<Ref<boolean>> } {
  const session = useSessionStore();
  const router = useRouter();
  const toasts = useToastsStore();
  const unsaved = useUnsavedStore();

  const { run, busy, error } = useAction(async () => {
    await session.signOut();
    await router.push({ name: "sign-in" });
  });

  async function signOut(): Promise<void> {
    if (!(await unsaved.mayLeave())) return;
    if (!(await run()) && error.value) toasts.failed("You are still signed in.", error.value);
  }

  return { signOut, leaving: busy };
}

// SPDX-License-Identifier: Apache-2.0

import { computed, type ComputedRef } from "vue";
import { useRoute, useRouter } from "vue-router";

import { MENU, SETTINGS, type Parts } from "@/content/menu";
import { useSessionStore } from "@/stores/session";

// useMenu is the menu for whoever is signed in and for the page they are at.
export function useMenu(): {
  here: ComputedRef<string>; // the part that the page belongs to
  inSettings: ComputedRef<boolean>;
  menu: ComputedRef<Parts[]>;
  settings: ComputedRef<Parts[]>;
} {
  const route = useRoute();
  const router = useRouter();
  const session = useSessionStore();

  const here = computed(() => String(route.meta.part ?? route.name));
  const inSettings = computed(() => SETTINGS.some((group) => group.parts.some((part) => part.to === here.value)));

  const reached = (groups: Parts[]): Parts[] =>
    groups
      .map((group) => ({
        ...group,
        parts: group.parts.filter(({ to }) => session.can(router.resolve({ name: to }).meta.role ?? "viewer")),
      }))
      .filter((group) => group.parts.length);

  return {
    here,
    inSettings,
    menu: computed(() => reached(MENU)),
    settings: computed(() => reached(SETTINGS)),
  };
}

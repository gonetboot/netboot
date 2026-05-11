// SPDX-License-Identifier: Apache-2.0

import { computed, type ComputedRef } from "vue";

import type { Network } from "@/api/types";
import type { Listed } from "@/features/machines/api";
import { useFree } from "@/features/machines/composables/useFree";
import { addressTaken } from "@/features/machines/taken";
import type { Free } from "@/features/networks/api";

// Wanted is an address that machines are to have on a network: one that somebody writes, or the next ones that are free.
interface Wanted {
  on: Network | undefined;
  written: string;
  next?: Free & { count: number };
}

// useAddress is which addresses they would be given, and what is wrong with the one that is written.
export function useAddress(
  wanted: () => Wanted,
  machines: () => Listed[],
  me?: number,
): { given: ComputedRef<string[] | undefined>; wrong: ComputedRef<string> } {
  const taken = computed(() => addressTaken(wanted().written, wanted().on, machines(), me));
  const free = useFree(() => {
    const { on, written, next } = wanted();
    if (!on) return undefined;
    return taken.value ? { on: on.id, after: written.trim() } : next && { on: on.id, ...next };
  });

  const wrong = computed(() => {
    const { on, next } = wanted();
    const first = free.value?.[0];
    if (taken.value) return first ? `${taken.value} The next free one is ${first}.` : taken.value;
    if (!free.value || free.value.length >= next!.count) return "";
    return `${on!.name} has ${first ? "not enough addresses" : "no address"} left that ${first ? "are" : "is"} free.`;
  });
  return { given: computed(() => (taken.value ? undefined : free.value)), wrong };
}

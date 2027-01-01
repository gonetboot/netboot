// SPDX-License-Identifier: Apache-2.0

import { computed, ref, shallowRef, type ComputedRef, type Ref } from "vue";

import type { Listed } from "@/features/machines/api";

// Picks is machines that somebody picks, to do something with all of them.
export interface Picks {
  on: Ref<boolean>; // a machine that is pressed is picked, and does not open
  machines: ComputedRef<Listed[]>;
  has: (id: number) => boolean;
  press: (id: number, upTo: boolean) => void; // with all between it and the one before
  pressAll: (of: Listed[]) => void; // or none of them, when all are picked
  end: () => void;
}

// usePicks goes by the machines that are shown, in their order. One that is not among them does not count as picked until it
// is shown again: nothing is done to a machine that nobody sees.
export function usePicks(shown: () => Listed[]): Picks {
  const on = ref(false);
  const wanted = shallowRef(new Set<number>());
  const machines = computed(() => shown().filter(({ id }) => wanted.value.has(id)));
  const picked = computed(() => new Set(machines.value.map(({ id }) => id)));
  const has = (id: number): boolean => picked.value.has(id);
  let last = 0;

  function change(ids: number[], takes: boolean): void {
    const now = new Set(wanted.value);
    for (const id of ids) {
      if (takes) now.add(id);
      else now.delete(id);
    }
    wanted.value = now;
  }

  function press(id: number, upTo: boolean): void {
    const order = shown().map((one) => one.id);
    const [from, to] = [order.indexOf(last), order.indexOf(id)].toSorted((a, b) => a - b) as [number, number];
    change(upTo && from >= 0 ? order.slice(from, to + 1) : [id], !has(id));
    last = id;
  }

  const pressAll = (of: Listed[]): void =>
    change(
      of.map(({ id }) => id),
      !of.every(({ id }) => has(id)),
    );

  function end(): void {
    on.value = false;
    wanted.value = new Set();
    last = 0;
  }

  return { on, machines, has, press, pressAll, end };
}

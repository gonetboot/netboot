// SPDX-License-Identifier: Apache-2.0

import type { Ref } from "vue";

import type { Machine } from "@/api/types";
import { useAction } from "@/composables/useAction";
import { start, toOwnDisks } from "@/features/machines/api";
import { keepingDisks } from "@/features/machines/words";
import { useToastsStore } from "@/stores/toasts";
import type { Deed } from "@/utils/machines";

// useAtOnce is for what a machine is asked to do with one press, because nothing is lost by it: to start what it boots
// once, or to keep its own disk.
export function useAtOnce(done: () => void): {
  ask: (machine: Machine, to: NonNullable<Deed["does"]>) => Promise<void>;
  busy: Readonly<Ref<boolean>>;
} {
  const toasts = useToastsStore();

  const { run, busy, error } = useAction(async (machine: Machine, to: NonNullable<Deed["does"]>) => {
    if (to === "own_disk") {
      await toOwnDisks([machine.id]);
      toasts.done(...keepingDisks([machine]));
      return;
    }
    const { not_asked } = await start([machine]);
    if (not_asked[0]) toasts.failed("Nothing would happen.", not_asked[0].why);
    else toasts.done(`${machine.name} starts ${machine.system} at its next boot.`, "Its own disk after that.");
  });

  async function ask(machine: Machine, to: NonNullable<Deed["does"]>): Promise<void> {
    if (!(await run(machine, to)) && error.value) toasts.failed("That did not work.", error.value);
    done();
  }
  return { ask, busy };
}

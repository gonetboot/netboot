// SPDX-License-Identifier: Apache-2.0

import type { Step } from "@/components/BaseSteps.vue";
import type { MachineInFull } from "@/features/machines/api";
import { timeLeft } from "@/utils/machines";
import { lasting, toTheSecond } from "@/utils/time";

// stepsOf is the last install of a machine, a step after another: how far it came, and what is still to come.
export function stepsOf({ install, state, minutes_left }: MachineInFull, now: Date): Step[] {
  if (!install) return [];
  const { system, bootloader_at, started_at, answered_at, ended_at, restarted_at } = install;
  const done = (words: string, at: string | null): Step => ({
    words,
    state: "done",
    when: at ? toTheSecond(new Date(at)) : undefined,
  });
  const todo = (words: string): Step => ({ words, state: "todo" });

  const steps: Step[] = [];
  if (bootloader_at) steps.push(done("Got its bootloader", bootloader_at));
  // One that stopped at once was never given its script.
  if (state !== "stopped" || answered_at || started_at !== ended_at)
    steps.push(done("Fetched its boot script", started_at));
  if (answered_at) steps.push(done("Fetched its answer file", answered_at));

  switch (state) {
    case "booting":
      return [
        ...steps,
        todo("Fetches its answer file"),
        todo(`Installs ${system}`),
        todo("Restarts from its own disk"),
      ];
    case "installing":
      return [
        ...steps,
        { words: `Installing ${system}`, state: "now", when: timeLeft({ minutes_left }) },
        todo("Restarts from its own disk"),
      ];
    case "silent":
      return [...steps, { words: "Nothing since", state: "unknown", when: lasting(new Date(started_at), now) }];
    case "stopped":
      return [
        ...steps,
        { ...done(answered_at ? "Stopped installing" : `Did not start ${system}`, ended_at), state: "bad" },
      ];
    default:
      return [
        ...steps,
        done(`Installed ${system}`, ended_at),
        restarted_at ? done("Restarted from its own disk", restarted_at) : todo("Restarts from its own disk"),
      ];
  }
}

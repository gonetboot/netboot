// SPDX-License-Identifier: Apache-2.0

import type { RouteLocationRaw } from "vue-router";

import type { ItsFile, Machine, Named } from "@/api/types";
import { STATES, type State } from "@/content/states";
import { pageOf } from "@/utils/pages";
import { ago, began, lasting } from "@/utils/time";
import { count, listed, sentence } from "@/utils/words";

// timeLeft is how long an install will take still, and nothing where nobody can say.
export const timeLeft = (machine: Pick<Machine, "minutes_left">): string =>
  machine.minutes_left ? `${machine.minutes_left} min left` : "";

// wordFor is what stands under the picture of a machine. One that is installed needs no word.
export function wordFor(machine: Pick<Machine, "state" | "minutes_left">): string {
  if (machine.state === "installed") return "";
  return (machine.state === "installing" && timeLeft(machine)) || STATES[machine.state].word;
}

// isInstalling reports whether an install goes on, as far as Netboot has heard.
export const isInstalling = ({ state }: Pick<Machine, "state">): boolean =>
  state === "booting" || state === "installing";

// lastHeard is what a machine did last that is silent. It has a reason only when it never asked for its answer file, and
// then nothing was installed.
export const lastHeard = ({ reason }: Pick<Machine, "reason">, system = ""): string =>
  reason ? "It got its boot script" : `It began installing ${system}`.trimEnd();

// lacking says what keeps a boot entry from being booted, after its name: "has no kernel yet".
export const lacking = (lacks: string[]): string =>
  lacks.length === 1 ? `has no ${lacks[0]} yet` : `still needs ${listed(lacks)}`;

// Story is how a machine is doing, in words.
export interface Story {
  line: string; // in short, beside its name: Installed yesterday
  said: string; // in a sentence or two
  trouble?: Trouble; // where it needs somebody
  deed?: Deed; // what there is to do
}

// Trouble is what went wrong, in words that go on after the name of the machine: "web01 found no disk to install on". And
// what more there is to say of it, if anything.
export interface Trouble {
  what: string;
  more: string;
}

// Deed is something to do about a machine, for whoever may. There is a page to do it on, or the server is asked at once.
export interface Deed {
  words: string; // on its button
  to?: RouteLocationRaw;
  does?: "start" | "own_disk";
}

// storyOf says it. What its group is called is needed to lead there.
export const storyOf = (machine: Machine, now: Date, group?: ItsGroup): Story =>
  STORIES[machine.state](machine, machine.at ? new Date(machine.at) : now, now, group);

export type ItsGroup = Pick<Named, "name"> | null | undefined;

const STORIES: Record<State, (machine: Machine, at: Date, now: Date, group: ItsGroup) => Story> = {
  nothing: (machine) => ({
    line: "Nothing to boot yet",
    said: "Neither it nor a group of its own says what it boots. Until then it goes to its own disk.",
    deed: { words: "Choose what it boots", to: pageOf("machine-edit", machine) },
  }),
  ready: ({ system, installs }) => ({
    line: `${installs ? "Installs" : "Starts"} at its next boot`,
    said: `Restart it from the network, and it ${installs ? "installs" : "starts"} ${system}. Nothing happens until then.`,
    deed: { words: "Keep its own disk", does: "own_disk" },
  }),
  cannot_boot(machine, _at, _now, group) {
    const { system, lacks, reason } = machine;
    const line = "Can’t boot";
    if (reason)
      return {
        line,
        said: `Its installer can’t read its answer file: ${reason} Until it has another one, it goes to its own disk.`,
        trouble: { what: "can’t read its answer file", more: reason },
        deed: whereFrom(machine, machine.template!.from, group),
      };
    return {
      line,
      said: `It would not start ${system} as it is set up: the entry ${lacking(lacks)}.`,
      trouble: { what: "can’t boot", more: `${system} ${lacking(lacks)}.` },
      deed: whereFrom(machine, "boot_entry", group),
    };
  },
  booting: (machine, at, now) => ({
    line: "Just booted",
    said: `Starting the installer of ${machine.last_install}. It began ${began(at, now)}.`,
    deed: startOver(machine),
  }),
  installing: (machine, at, now) => ({
    line: machine.minutes_left ? `${count(machine.minutes_left, "minute")} left` : "Installing now",
    said: `Installing ${machine.last_install}. It began ${began(at, now)}${usually(machine)}.`,
    deed: startOver(machine),
  }),
  silent(machine, at, now) {
    const { what } = machine.reason ? whyStopped(machine.reason) : { what: "has not reported back" };
    return {
      line: `No word for ${lasting(at, now)}`,
      said: `${lastHeard(machine, machine.last_install)} ${began(at, now)}, and ${what}. ${SILENT}`,
      trouble: { what, more: SILENT },
      deed: again(machine),
    };
  },
  stopped(machine, at, now) {
    const trouble = whyStopped(machine.reason);
    return {
      line: `Stopped ${ago(at, now, true)}`,
      said: `${trouble.more || `It ${trouble.what}.`} ${untilAgain(machine)}`,
      trouble,
      deed: again(machine),
    };
  },
  installed: (machine, at, now) => ({
    line: `Installed ${ago(at, now, true)}`,
    said: `${machine.last_install} was installed on it ${began(at, now)}, and it boots from its own disk.`,
    deed: again(machine),
  }),
  own_disk: (machine) => ({
    line: "Boots from its own disk",
    said: `Netboot sends it to its own disk each time. It can be given ${machine.system} whenever you want.`,
    deed: again(machine),
  }),
};

// whereFrom leads to whatever says what it boots, or what answers its installer.
function whereFrom(machine: Machine, from: ItsFile["from"], group: ItsGroup): Deed {
  if (from === "machine") return { words: "Choose another answer file", to: pageOf("machine-edit", machine) };
  if (from === "group" && group)
    return { words: "Open its group", to: pageOf("group", { id: machine.group_id!, name: group.name }) };
  return {
    words: "Open the boot entry",
    to: pageOf("boot-entry", { id: machine.boot_entry_id!, name: machine.system }),
  };
}

// untilAgain is what a machine does that stopped, for as long as nobody has it try once more.
export const untilAgain = ({ installs }: Pick<Machine, "installs">): string =>
  `Until it is ${installs ? "installed" : "started"} again it boots from its own disk.`;

const SILENT = "It may have lost its power, or be waiting at a question on its screen.";

// An installer can say anything. What it says of the machine, in one sentence, goes on after its name. A version has a
// full stop in it too.
function whyStopped(reason: string): Trouble {
  const what = /^It ((?:[^.]|\.(?=\S))+)\.?$/.exec(reason)?.[1];
  if (what) return { what, more: "" };
  const more = reason
    ? `The installer said: ${sentence(reason)}`
    : "The installer did not say why. The screen of the machine may.";
  return { what: "stopped installing", more };
}

// It may be installing something else than what it is set to boot now, and how long that takes is not known.
const usually = ({ last_install, system, usual_minutes }: Machine): string =>
  usual_minutes && last_install === system ? `, and it usually takes ${count(usual_minutes, "minute")} here` : "";

// startOver is for an install that goes on for Netboot, and that somebody has seen fail on the screen of the machine.
function startOver(machine: Machine): Deed | undefined {
  const { system, installs, last_install } = machine;
  if (!installs) return undefined;
  return { ...again(machine), words: last_install === system ? "Start over…" : `Install ${system} instead…` };
}

function again(machine: Machine): Deed {
  const { system, installs, last_install } = machine;
  if (!installs) return { words: `Boot ${system} once`, does: "start" };
  const words = last_install === system ? "Install again…" : `Install ${system}…`;
  return { words, to: { ...pageOf("machine", machine), query: { again: null } } };
}
